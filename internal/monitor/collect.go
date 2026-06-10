// Package monitor 实现按需的服务器资源采集与应用存活检查。
//
// 设计要点（与部署引擎同构）：按需启动、引用计数、零持久化。
// 仅当有浏览器订阅某服务器的监控 WS 时才建立 SSH 长连采集；
// 最后一个订阅者断开即停止。采集数据只经 WS 推送，后端不落盘。
package monitor

import (
	"fmt"
	"strconv"
	"strings"

	"portkey/internal/store"
)

// Frame 是一次服务器资源采样（数值单位见字段注释）。
type Frame struct {
	CPUPercent  float64 `json:"cpu_percent"`   // CPU 使用率 0-100
	MemUsedMB   float64 `json:"mem_used_mb"`   // 已用内存 MB
	MemTotalMB  float64 `json:"mem_total_mb"`  // 总内存 MB
	DiskUsedMB  float64 `json:"disk_used_mb"`  // 根分区已用 MB
	DiskTotalMB float64 `json:"disk_total_mb"` // 根分区总量 MB
	Load1       float64 `json:"load1"`         // 1 分钟负载
}

// HealthResult 是单个项目的存活检查结果。
type HealthResult struct {
	ProjectID string `json:"project_id"`
	Name      string `json:"name"`
	Status    string `json:"status"` // ok | down | unconfigured
}

// Sample 是一次采集推送给前端的完整消息：资源帧 + 该服务器上各项目存活。
type Sample struct {
	Resource Frame          `json:"resource"`
	Health   []HealthResult `json:"health"`
	Error    string         `json:"error,omitempty"` // 采集失败时非空，前端据此标红
}

// collectScript 采集 /proc 原始数据，CPU 取前后两帧（间隔 0.3s）的原始计数，
// 由 Go 侧做差值计算，便于单元测试且不在 shell 里堆砌算术。
// 输出按行 key:value，非 Linux 目标各字段缺失时由解析侧优雅降级为 0。
const collectScript = `
echo "cpu1:$(grep '^cpu ' /proc/stat 2>/dev/null | sed 's/^cpu *//')"
sleep 0.3
echo "cpu2:$(grep '^cpu ' /proc/stat 2>/dev/null | sed 's/^cpu *//')"
echo "memtotal:$(awk '/^MemTotal:/{print $2}' /proc/meminfo 2>/dev/null)"
echo "memavail:$(awk '/^MemAvailable:/{print $2}' /proc/meminfo 2>/dev/null)"
echo "disk:$(df -Pk / 2>/dev/null | awk 'NR==2{print $3" "$2}')"
echo "load:$(awk '{print $1}' /proc/loadavg 2>/dev/null)"
`

// BuildCollectScript 组装一次采集的完整脚本：资源采集 + 每个项目的存活检查。
// 全部合并到单次 SSH 往返，减少开销。health 行格式 health:<projectID>:<ok|down>。
func BuildCollectScript(projects []store.Project) string {
	var b strings.Builder
	b.WriteString(collectScript)
	for _, p := range projects {
		cmd := healthCommand(p.Health)
		if cmd == "" {
			continue // 未配置存活检查：不发命令，解析侧记为 unconfigured
		}
		fmt.Fprintf(&b, "echo \"health:%s:$(%s)\"\n", p.ID, cmd)
	}
	return b.String()
}

// healthCommand 返回一条「打印 ok 或 down」的 shell 命令；未配置返回空串。
// 在目标服务器上经 SSH 执行，故 localhost 端口/进程也探得到。
func healthCommand(h store.HealthCheck) string {
	t := strings.TrimSpace(h.Target)
	if t == "" {
		return ""
	}
	switch h.Type {
	case "http":
		// -sf：静默且对 4xx/5xx 返回失败；-m 5：5 秒超时。
		return fmt.Sprintf("curl -sf -m 5 -o /dev/null %q && echo ok || echo down", t)
	case "tcp":
		// bash 的 /dev/tcp 伪设备，timeout 防止挂死；大多数 Linux 自带 bash。
		return fmt.Sprintf("timeout 5 bash -c 'echo > /dev/tcp/127.0.0.1/%s' 2>/dev/null && echo ok || echo down", t)
	case "process":
		return fmt.Sprintf("pgrep -f %q >/dev/null && echo ok || echo down", t)
	}
	return ""
}

// ParseFrame 从采集脚本输出解析资源帧（纯函数）。缺失/非法字段降级为 0。
func ParseFrame(raw string) Frame {
	var f Frame
	var cpu1, cpu2 string
	for _, line := range strings.Split(raw, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch k {
		case "cpu1":
			cpu1 = v
		case "cpu2":
			cpu2 = v
		case "memtotal":
			f.MemTotalMB = kbToMB(v)
		case "memavail":
			// 先把 avail 暂存到 MemUsedMB，下方与 total 相减得真正已用。
			f.MemUsedMB = kbToMB(v)
		case "disk":
			used, total, ok := strings.Cut(v, " ")
			if ok {
				f.DiskUsedMB = kbToMB(used)
				f.DiskTotalMB = kbToMB(total)
			}
		case "load":
			f.Load1, _ = strconv.ParseFloat(v, 64)
		}
	}
	// memavail 暂存值转为已用 = total - avail（避免再开一个字段）。
	if f.MemTotalMB > 0 {
		avail := f.MemUsedMB
		f.MemUsedMB = f.MemTotalMB - avail
		if f.MemUsedMB < 0 {
			f.MemUsedMB = 0
		}
	}
	f.CPUPercent = cpuPercent(cpu1, cpu2)
	return f
}

// ParseHealth 从采集脚本输出解析各项目存活状态，返回 projectID -> status。
// 仅含输出里出现的 health 行；未出现的项目由调用方记为 unconfigured。
func ParseHealth(raw string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		rest, ok := strings.CutPrefix(line, "health:")
		if !ok {
			continue
		}
		id, status, ok := strings.Cut(rest, ":")
		if !ok {
			continue
		}
		status = strings.TrimSpace(status)
		if status != "ok" {
			status = "down" // 任何非 ok（含空、错误）一律记为 down
		}
		out[id] = status
	}
	return out
}

// cpuPercent 由前后两帧 /proc/stat 的 cpu 聚合行计算使用率。
// 字段顺序：user nice system idle iowait irq softirq steal ...；
// 空闲 = idle + iowait（索引 3、4）。任一帧非法则返回 0。
func cpuPercent(line1, line2 string) float64 {
	a, ok1 := parseCPUFields(line1)
	b, ok2 := parseCPUFields(line2)
	if !ok1 || !ok2 {
		return 0
	}
	var total1, total2 float64
	for _, v := range a {
		total1 += v
	}
	for _, v := range b {
		total2 += v
	}
	idle1 := a[3] + a[4]
	idle2 := b[3] + b[4]
	dTotal := total2 - total1
	dIdle := idle2 - idle1
	if dTotal <= 0 {
		return 0
	}
	pct := (dTotal - dIdle) / dTotal * 100
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return pct
}

// parseCPUFields 解析 /proc/stat cpu 行（已去 'cpu' 标签），至少需 5 个字段。
func parseCPUFields(s string) ([]float64, bool) {
	fields := strings.Fields(s)
	if len(fields) < 5 {
		return nil, false
	}
	out := make([]float64, len(fields))
	for i, f := range fields {
		v, err := strconv.ParseFloat(f, 64)
		if err != nil {
			return nil, false
		}
		out[i] = v
	}
	return out, true
}

func kbToMB(s string) float64 {
	kb, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return kb / 1024
}
