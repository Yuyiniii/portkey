package monitor

import (
	"math"
	"strings"
	"testing"

	"portkey/internal/store"
)

func approx(a, b float64) bool { return math.Abs(a-b) < 0.01 }

func TestParseFrame(t *testing.T) {
	raw := strings.Join([]string{
		"cpu1:100 0 50 800 50 0 0 0",    // total=1000 idle=850
		"cpu2:150 0 100 1600 100 0 0 0", // total=1950 idle=1700 → dTotal=950 dIdle=850 → busy=100 → 10.53%
		"memtotal:2048000",              // 2000 MB
		"memavail:1024000",              // 1000 MB avail → used=1000
		"disk:5242880 10485760",         // used=5120MB total=10240MB
		"load:0.42",
	}, "\n")
	f := ParseFrame(raw)
	if !approx(f.MemTotalMB, 2000) || !approx(f.MemUsedMB, 1000) {
		t.Errorf("mem: used=%v total=%v", f.MemUsedMB, f.MemTotalMB)
	}
	if !approx(f.DiskUsedMB, 5120) || !approx(f.DiskTotalMB, 10240) {
		t.Errorf("disk: used=%v total=%v", f.DiskUsedMB, f.DiskTotalMB)
	}
	if !approx(f.Load1, 0.42) {
		t.Errorf("load=%v", f.Load1)
	}
	// busy delta 100 / total delta 950 ≈ 10.526%
	if f.CPUPercent < 10.4 || f.CPUPercent > 10.6 {
		t.Errorf("cpu=%v 期望约 10.53", f.CPUPercent)
	}
}

func TestParseFrameDegradesGracefully(t *testing.T) {
	// 非 Linux / 字段缺失：不 panic，全 0。
	f := ParseFrame("cpu1:\ncpu2:\nmemtotal:\nmemavail:\ndisk:\nload:\n")
	if f.CPUPercent != 0 || f.MemTotalMB != 0 || f.Load1 != 0 {
		t.Errorf("缺失字段应降级为 0: %+v", f)
	}
	// 完全空输入。
	if got := ParseFrame(""); got.CPUPercent != 0 {
		t.Errorf("空输入应为零值: %+v", got)
	}
}

func TestCPUPercentEdgeCases(t *testing.T) {
	// 两帧相同 → dTotal=0 → 0%
	if p := cpuPercent("10 0 10 80 0", "10 0 10 80 0"); p != 0 {
		t.Errorf("无变化应 0%%，得 %v", p)
	}
	// 满载：空闲无增长，总量增长 → 100%
	if p := cpuPercent("0 0 0 100 0", "100 0 0 100 0"); p != 100 {
		t.Errorf("满载应 100%%，得 %v", p)
	}
	// 字段不足 → 0
	if p := cpuPercent("1 2 3", "1 2 3"); p != 0 {
		t.Errorf("字段不足应 0%%，得 %v", p)
	}
}

func TestHealthCommand(t *testing.T) {
	cases := []struct {
		h    store.HealthCheck
		want string
	}{
		{store.HealthCheck{Type: "http", Target: "http://localhost:8080/h"}, "curl -sf -m 5"},
		{store.HealthCheck{Type: "tcp", Target: "8080"}, "/dev/tcp/127.0.0.1/8080"},
		{store.HealthCheck{Type: "process", Target: "app.jar"}, "pgrep -f"},
		{store.HealthCheck{Type: "", Target: ""}, ""},
		{store.HealthCheck{Type: "http", Target: ""}, ""},   // 目标为空不生成
		{store.HealthCheck{Type: "bogus", Target: "x"}, ""}, // 未知类型不生成
	}
	for _, c := range cases {
		got := healthCommand(c.h)
		if c.want == "" {
			if got != "" {
				t.Errorf("%+v 应不生成命令，得 %q", c.h, got)
			}
			continue
		}
		if !strings.Contains(got, c.want) || !strings.Contains(got, "echo ok") {
			t.Errorf("%+v 命令缺少 %q 或 echo ok: %q", c.h, c.want, got)
		}
	}
}

func TestBuildCollectScript(t *testing.T) {
	projects := []store.Project{
		{ID: "p1", Health: store.HealthCheck{Type: "tcp", Target: "8080"}},
		{ID: "p2"}, // 未配置：不出现在脚本里
	}
	script := BuildCollectScript(projects)
	if !strings.Contains(script, "cpu1:") || !strings.Contains(script, "load:") {
		t.Error("应含资源采集")
	}
	if !strings.Contains(script, "health:p1:") {
		t.Error("应含 p1 存活检查")
	}
	if strings.Contains(script, "health:p2:") {
		t.Error("未配置的 p2 不应出现")
	}
}

func TestParseHealth(t *testing.T) {
	raw := strings.Join([]string{
		"cpu1:1 2 3 4 5",
		"health:p1:ok",
		"health:p2:down",
		"health:p3:", // 空 → down
		"load:0.1",
	}, "\n")
	h := ParseHealth(raw)
	if h["p1"] != "ok" {
		t.Errorf("p1 应 ok，得 %q", h["p1"])
	}
	if h["p2"] != "down" || h["p3"] != "down" {
		t.Errorf("p2/p3 应 down: %v", h)
	}
	if _, exists := h["p4"]; exists {
		t.Error("未出现的项目不应在 map 中")
	}
}
