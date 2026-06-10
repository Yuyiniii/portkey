// Portkey — 轻量级 SSH 自动部署平台。单一二进制，内嵌前端。
//
// 子命令：
//
//	portkey init     生成默认配置文件与数据目录
//	portkey start    启动服务（默认监听 :8123）
//	portkey install  生成并注册 systemd 服务
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"

	"portkey/internal/api"
	"portkey/internal/config"
	"portkey/internal/deploy"
	"portkey/internal/hub"
	"portkey/internal/store"
)

const configPath = "portkey.toml"

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}
	switch os.Args[1] {
	case "init":
		cmdInit()
	case "start":
		cmdStart()
	case "install":
		cmdInstall()
	default:
		usage()
		os.Exit(1)
	}
}

func usage() {
	fmt.Println("用法: portkey <init|start|install>")
}

func cmdInit() {
	cfg := config.Default()
	if _, err := os.Stat(configPath); err == nil {
		log.Printf("%s 已存在，跳过", configPath)
		loaded, _ := config.Load(configPath)
		cfg = loaded
	} else if err := config.Save(configPath, cfg); err != nil {
		log.Fatalf("写入配置失败: %v", err)
	}

	st := store.New(cfg.Server.DataDir)
	if err := st.EnsureLayout(); err != nil {
		log.Fatalf("创建数据目录失败: %v", err)
	}
	if err := st.EnsureBuiltinTemplates(); err != nil {
		log.Fatalf("写入内置模板失败: %v", err)
	}
	fmt.Printf("初始化完成。配置: %s，数据目录: %s\n", configPath, cfg.Server.DataDir)
	fmt.Println("⚠ 请修改 portkey.toml 中的默认密码后再 portkey start")
}

func cmdStart() {
	cfg, err := config.Load(configPath)
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}
	st := store.New(cfg.Server.DataDir)
	if err := st.EnsureLayout(); err != nil {
		log.Fatalf("初始化数据目录失败: %v", err)
	}
	_ = st.EnsureBuiltinTemplates()

	h := hub.New()
	engine := deploy.NewEngine(st, h, cfg.Deploy.DefaultTimeout, cfg.Log.KeepDays, cfg.Log.KeepCount)
	srv := api.NewServer(cfg, st, engine)

	addr := ":" + strconv.Itoa(cfg.Server.Port)
	log.Printf("Portkey 启动，监听 %s", addr)
	if err := http.ListenAndServe(addr, srv.Handler()); err != nil {
		log.Fatalf("服务退出: %v", err)
	}
}

func cmdInstall() {
	exe, err := os.Executable()
	if err != nil {
		log.Fatalf("无法定位可执行文件: %v", err)
	}
	exe, _ = filepath.Abs(exe)
	wd, _ := os.Getwd()

	unit := fmt.Sprintf(`[Unit]
Description=Portkey SSH Deploy Platform
After=network.target

[Service]
Type=simple
WorkingDirectory=%s
ExecStart=%s start
Restart=on-failure
RestartSec=3

[Install]
WantedBy=multi-user.target
`, wd, exe)

	const unitPath = "/etc/systemd/system/portkey.service"
	if err := os.WriteFile(unitPath, []byte(unit), 0o644); err != nil {
		log.Fatalf("写入 systemd 单元失败（需 root 权限）: %v", err)
	}
	if err := exec.Command("systemctl", "daemon-reload").Run(); err != nil {
		log.Printf("systemctl daemon-reload 失败: %v", err)
	}
	fmt.Printf("已写入 %s\n", unitPath)
	fmt.Println("启用并启动：systemctl enable portkey && systemctl start portkey")
}
