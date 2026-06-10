package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"portkey/internal/sshx"
	"portkey/internal/store"
)

// serverPayload 兼容两种私钥提供方式：key（文件路径）或 key_content（粘贴内容）。
type serverPayload struct {
	store.Server
	KeyContent string `json:"key_content"`
}

// serverView 在返回时附带硬件信息缓存。
type serverView struct {
	store.Server
	Hardware *sshx.HardwareInfo `json:"hardware"`
}

func (s *Server) handleListServers(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.Servers()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	views := make([]serverView, len(list))
	s.mu.RLock()
	for i, srv := range list {
		views[i] = serverView{Server: srv, Hardware: s.hwCache[srv.ID]}
	}
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, views)
}

// persistKeyContent 把粘贴的私钥写入 keys 目录并返回路径。
func (s *Server) persistKeyContent(id, content string) (string, error) {
	if err := os.MkdirAll(s.store.KeysDir(), 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(s.store.KeysDir(), id+".pem")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

func (s *Server) handleCreateServer(w http.ResponseWriter, r *http.Request) {
	var p serverPayload
	if err := decode(r, &p); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	p.ID = newID("srv")
	if p.Port == 0 {
		p.Port = 22
	}
	if p.KeyContent != "" {
		path, err := s.persistKeyContent(p.ID, p.KeyContent)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		p.Key = path
	}
	list, _ := s.store.Servers()
	list = append(list, p.Server)
	if err := s.store.SaveServers(list); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, p.Server)
}

func (s *Server) handleUpdateServer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var p serverPayload
	if err := decode(r, &p); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	list, _ := s.store.Servers()
	found := false
	for i := range list {
		if list[i].ID == id {
			p.ID = id
			if p.KeyContent != "" {
				path, err := s.persistKeyContent(id, p.KeyContent)
				if err != nil {
					writeErr(w, http.StatusInternalServerError, err.Error())
					return
				}
				p.Key = path
			}
			list[i] = p.Server
			found = true
			break
		}
	}
	if !found {
		writeErr(w, http.StatusNotFound, "服务器不存在")
		return
	}
	if err := s.store.SaveServers(list); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, p.Server)
}

func (s *Server) handleDeleteServer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	list, _ := s.store.Servers()
	out := list[:0]
	for _, srv := range list {
		if srv.ID != id {
			out = append(out, srv)
		}
	}
	if err := s.store.SaveServers(out); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.mu.Lock()
	delete(s.hwCache, id)
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleTestServer 测试 SSH 连接并采集硬件信息，结果缓存在内存。
func (s *Server) handleTestServer(w http.ResponseWriter, r *http.Request) {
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
	defer client.Close()

	// 密码认证连通后：自动生成密钥、写入服务器 authorized_keys、
	// 保存私钥并切换为密钥认证，之后免密更安全。
	keySaved := false
	if srv.Auth == "password" {
		if err := s.setupKeyAuth(srv, client); err != nil {
			writeErr(w, http.StatusBadGateway, "自动保存密钥失败: "+err.Error())
			return
		}
		keySaved = true
	}

	info, err := client.Probe()
	if err != nil {
		writeErr(w, http.StatusBadGateway, "采集硬件信息失败: "+err.Error())
		return
	}
	s.mu.Lock()
	s.hwCache[srv.ID] = info
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"connected": true, "hardware": info, "key_saved": keySaved,
	})
}

// setupKeyAuth 生成密钥对、安装到远端、保存私钥，并把服务器改为密钥认证、清空密码。
func (s *Server) setupKeyAuth(srv *store.Server, client *sshx.Client) error {
	privPEM, authLine, err := sshx.GenerateKeyPair()
	if err != nil {
		return err
	}
	if err := client.InstallAuthorizedKey(authLine); err != nil {
		return err
	}
	if err := os.MkdirAll(s.store.KeysDir(), 0o700); err != nil {
		return err
	}
	keyPath := filepath.Join(s.store.KeysDir(), srv.ID+".pem")
	if err := os.WriteFile(keyPath, privPEM, 0o600); err != nil {
		return err
	}
	// 持久化：切换为密钥认证，清空密码。
	list, err := s.store.Servers()
	if err != nil {
		return err
	}
	for i := range list {
		if list[i].ID == srv.ID {
			list[i].Auth = "key"
			list[i].Key = keyPath
			list[i].Password = ""
			*srv = list[i]
			break
		}
	}
	return s.store.SaveServers(list)
}

// handleExecServer 在服务器上执行任意命令（Web 终端的单命令模式）。
func (s *Server) handleExecServer(w http.ResponseWriter, r *http.Request) {
	srv, err := s.store.Server(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "服务器不存在")
		return
	}
	var req struct {
		Command string `json:"command"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	client, err := sshx.Dial(*srv)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	defer client.Close()
	out, runErr := client.Exec(req.Command)
	resp := map[string]interface{}{"output": out}
	if runErr != nil {
		resp["error"] = runErr.Error()
	}
	writeJSON(w, http.StatusOK, resp)
}

// handleDeployKey 在目标服务器上生成（如无）并返回部署公钥。
// 用户将公钥添加到 git 平台的 Deploy Key，使 ssh 认证的私有仓库可被拉取。
func (s *Server) handleDeployKey(w http.ResponseWriter, r *http.Request) {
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
	defer client.Close()
	out, err := client.Exec(`[ -f ~/.ssh/id_ed25519 ] || ssh-keygen -t ed25519 -N '' -f ~/.ssh/id_ed25519 -q; cat ~/.ssh/id_ed25519.pub`)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "生成/读取部署公钥失败: "+strings.TrimSpace(out))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"public_key": strings.TrimSpace(out)})
}
