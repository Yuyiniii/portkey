package sshx

import (
	"strings"
)

// HardwareInfo 是一次硬件 / 环境采集结果。
type HardwareInfo struct {
	CPU    string            `json:"cpu"`    // 核数
	Memory string            `json:"memory"` // 总内存 MB
	Disk   string            `json:"disk"`   // 根分区 已用/总量
	OS     string            `json:"os"`     // 系统版本
	Tools  map[string]string `json:"tools"`  // node/java/go/nvm/sdkman/gvm/pyenv -> 版本或 installed/none
}

// 一次性采集脚本，按行输出 key:value，便于解析。
const probeScript = `
echo cpu:$(nproc 2>/dev/null || echo ?)
echo mem:$(free -m 2>/dev/null | awk 'NR==2{print $2}')
echo disk:$(df -h / 2>/dev/null | awk 'NR==2{print $3"/"$2}')
echo os:$(grep PRETTY_NAME /etc/os-release 2>/dev/null | cut -d'"' -f2)
(command -v node >/dev/null && echo node:$(node --version)) || echo node:none
(command -v java >/dev/null && echo java:$(java -version 2>&1 | head -1 | awk -F'"' '{print $2}')) || echo java:none
(command -v go >/dev/null && echo go:$(go version | awk '{print $3}')) || echo go:none
(command -v docker >/dev/null && echo docker:$(docker --version 2>/dev/null | awk '{print $3}' | tr -d ',')) || echo docker:none
([ -d ~/.nvm ] && echo nvm:installed) || echo nvm:none
([ -d ~/.sdkman ] && echo sdkman:installed) || echo sdkman:none
([ -d ~/.gvm ] && echo gvm:installed) || echo gvm:none
([ -d ~/.pyenv ] && echo pyenv:installed) || echo pyenv:none
`

// Probe 执行采集脚本并解析为 HardwareInfo。
func (c *Client) Probe() (*HardwareInfo, error) {
	out, err := c.Exec(probeScript)
	if err != nil && out == "" {
		return nil, err
	}
	info := &HardwareInfo{Tools: map[string]string{}}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch k {
		case "cpu":
			info.CPU = v
		case "mem":
			info.Memory = v
		case "disk":
			info.Disk = v
		case "os":
			info.OS = v
		case "node", "java", "go", "docker", "nvm", "sdkman", "gvm", "pyenv":
			info.Tools[k] = v
		}
	}
	return info, nil
}
