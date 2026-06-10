package api

import (
	"context"
	"net/http"

	"portkey/internal/sshx"

	"github.com/gorilla/websocket"
)

// handleMonitorWS 推送某服务器的实时资源采样与项目存活状态。
// 订阅由 monitor.Manager 按需启动采集 goroutine；连接断开即退订，
// 末个订阅者断开时采集自动停止。
func (s *Server) handleMonitorWS(w http.ResponseWriter, r *http.Request) {
	if !s.wsAuthed(r) {
		writeErr(w, http.StatusUnauthorized, "未登录")
		return
	}
	serverID := r.PathValue("id")
	ch, cancel, err := s.monitor.Subscribe(serverID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "服务器不存在")
		return
	}
	defer cancel()

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	// 读协程：检测客户端断开。
	go func() {
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				cancel()
				return
			}
		}
	}()

	for sample := range ch {
		if err := conn.WriteJSON(sample); err != nil {
			return
		}
	}
}

// handleAppLogWS 实时推送项目的应用运行日志（执行项目配置的 log_command）。
// 只读：浏览器输入被忽略；连接断开即取消命令、关闭 SSH 会话（tail -f 等长驻命令也能干净掐断）。
func (s *Server) handleAppLogWS(w http.ResponseWriter, r *http.Request) {
	if !s.wsAuthed(r) {
		writeErr(w, http.StatusUnauthorized, "未登录")
		return
	}
	proj, err := s.store.Project(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "项目不存在")
		return
	}
	if proj.LogCommand == "" {
		writeErr(w, http.StatusBadRequest, "该项目未配置运行日志命令")
		return
	}
	srv, err := s.store.Server(proj.ServerID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "目标服务器不存在")
		return
	}
	client, err := sshx.Dial(*srv)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		client.Close()
		return
	}
	defer conn.Close()
	defer client.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 读协程：客户端断开 → 取消命令。
	go func() {
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				cancel()
				return
			}
		}
	}()

	// 流式执行 log_command，逐行写回 WS。命令退出或 ctx 取消时返回。
	err = client.Run(ctx, proj.Path, proj.LogCommand, func(line string) {
		_ = conn.WriteMessage(websocket.TextMessage, []byte(line))
	})
	if err != nil && ctx.Err() == nil {
		_ = conn.WriteMessage(websocket.TextMessage, []byte("✗ 日志命令结束: "+err.Error()))
	}
}
