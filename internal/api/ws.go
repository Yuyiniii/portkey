package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"sync"

	"portkey/internal/sshx"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	// 仅允许同源页面发起（终端 WS 等于命令执行）；无 Origin 头的非浏览器客户端放行。
	CheckOrigin: func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		if origin == "" {
			return true
		}
		u, err := url.Parse(origin)
		return err == nil && u.Host == r.Host
	},
}

// wsAuthed 校验 WebSocket 请求的登录态（依赖 Cookie）。
func (s *Server) wsAuthed(r *http.Request) bool {
	token := bearerOrCookie(r)
	if token == "" {
		return false
	}
	s.mu.RLock()
	_, ok := s.sessions[token]
	s.mu.RUnlock()
	return ok
}

// handleLogsWS 订阅项目部署日志并实时推送给前端。
func (s *Server) handleLogsWS(w http.ResponseWriter, r *http.Request) {
	if !s.wsAuthed(r) {
		writeErr(w, http.StatusUnauthorized, "未登录")
		return
	}
	pid := r.PathValue("id")
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	ch, cancel := s.engine.Hub().Subscribe(pid)
	defer cancel()

	// 读协程：检测客户端断开。
	go func() {
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				cancel()
				return
			}
		}
	}()

	for line := range ch {
		if err := conn.WriteMessage(websocket.TextMessage, []byte(line)); err != nil {
			return
		}
	}
}

// wsWriter 把 shell 输出作为二进制帧发送到 WebSocket（单写者使用）。
type wsWriter struct {
	conn *websocket.Conn
	mu   sync.Mutex
}

func (w *wsWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := w.conn.WriteMessage(websocket.BinaryMessage, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

// handleTerminalWS 在浏览器与服务器之间桥接一个交互式 SSH 终端。
//
// 协议：
//   - 浏览器 → 服务端：二进制帧 = 键盘输入字节；文本帧 = 控制消息（JSON，如 resize）。
//   - 服务端 → 浏览器：二进制帧 = shell 输出字节（交给 xterm.js 渲染）。
func (s *Server) handleTerminalWS(w http.ResponseWriter, r *http.Request) {
	if !s.wsAuthed(r) {
		writeErr(w, http.StatusUnauthorized, "未登录")
		return
	}
	srv, err := s.store.Server(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "服务器不存在")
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

	shell, err := client.OpenShell(120, 30, &wsWriter{conn: conn})
	if err != nil {
		conn.WriteMessage(websocket.BinaryMessage, []byte("打开 shell 失败: "+err.Error()+"\r\n"))
		return
	}
	defer shell.Close()

	// shell 退出 → 关闭 ws，解除读循环阻塞。
	go func() { shell.Wait(); conn.Close() }()

	for {
		mt, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if mt == websocket.TextMessage {
			var ctl struct {
				Type string `json:"type"`
				Cols int    `json:"cols"`
				Rows int    `json:"rows"`
			}
			if json.Unmarshal(data, &ctl) == nil && ctl.Type == "resize" && ctl.Cols > 0 && ctl.Rows > 0 {
				shell.Resize(ctl.Cols, ctl.Rows)
			}
			continue
		}
		if _, err := shell.Write(data); err != nil {
			return
		}
	}
}
