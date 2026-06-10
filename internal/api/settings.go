package api

import (
	"net/http"

	"portkey/internal/config"
)

// handleGetSettings 返回当前系统配置（不含密码明文）。
func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"port":            s.cfg.Server.Port,
		"data_dir":        s.cfg.Server.DataDir,
		"log_keep_days":   s.cfg.Log.KeepDays,
		"log_keep_count":  s.cfg.Log.KeepCount,
		"default_timeout": s.cfg.Deploy.DefaultTimeout,
	})
}

// handlePutSettings 更新密码 / 日志策略，并写回 portkey.toml。
// 注意：端口、data_dir 等需重启才生效。
func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password     *string `json:"password"`
		LogKeepDays  *int    `json:"log_keep_days"`
		LogKeepCount *int    `json:"log_keep_count"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if req.Password != nil && *req.Password != "" {
		// 密码写入与会话清空同锁：handleLogin 并发读密码时避免数据竞争。
		// 改密码后所有已登录会话立即失效（包括当前会话，前端会跳转重新登录）。
		s.mu.Lock()
		s.cfg.Server.Password = *req.Password
		s.sessions = map[string]struct{}{}
		s.mu.Unlock()
	}
	if req.LogKeepDays != nil {
		s.cfg.Log.KeepDays = *req.LogKeepDays
	}
	if req.LogKeepCount != nil {
		s.cfg.Log.KeepCount = *req.LogKeepCount
	}
	if err := config.Save("portkey.toml", s.cfg); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "note": "部分设置需重启生效"})
}
