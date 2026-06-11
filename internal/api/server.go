// Package api 提供 REST API、WebSocket 与静态前端服务。
// 路由基于 Go 1.22+ 标准库 net/http（方法 + 路径参数），不引入第三方框架。
package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sync"

	"portkey/internal/config"
	"portkey/internal/deploy"
	"portkey/internal/monitor"
	"portkey/internal/sshx"
	"portkey/internal/store"
)

// Server 聚合所有依赖并构建 http.Handler。
type Server struct {
	cfg    config.Config
	store  *store.Store
	engine *deploy.Engine

	monitor *monitor.Manager

	mu       sync.RWMutex
	sessions map[string]struct{}           // 有效登录 token
	hwCache  map[string]*sshx.HardwareInfo // serverID -> 硬件信息缓存
	whLog    *webhookLog                   // 每个项目最近 20 条 webhook 事件
	limiter  *loginLimiter                 // 登录失败限速
}

func NewServer(cfg config.Config, st *store.Store, engine *deploy.Engine) *Server {
	return &Server{
		cfg:      cfg,
		store:    st,
		engine:   engine,
		monitor:  monitor.NewManager(st),
		sessions: map[string]struct{}{},
		hwCache:  map[string]*sshx.HardwareInfo{},
		whLog:    newWebhookLog(),
		limiter:  newLoginLimiter(),
	}
}

// Handler 组装完整路由。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// 认证
	mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/auth/logout", s.handleLogout)

	// Dashboard
	mux.HandleFunc("GET /api/dashboard", s.auth(s.handleDashboard))

	// 系统设置
	mux.HandleFunc("GET /api/settings", s.auth(s.handleGetSettings))
	mux.HandleFunc("PUT /api/settings", s.auth(s.handlePutSettings))

	// 数据备份导出 / 导入
	mux.HandleFunc("GET /api/backup/export", s.auth(s.handleExportBackup))
	mux.HandleFunc("POST /api/backup/import", s.auth(s.handleImportBackup))

	// 服务器
	mux.HandleFunc("GET /api/servers", s.auth(s.handleListServers))
	mux.HandleFunc("POST /api/servers", s.auth(s.handleCreateServer))
	mux.HandleFunc("PUT /api/servers/{id}", s.auth(s.handleUpdateServer))
	mux.HandleFunc("DELETE /api/servers/{id}", s.auth(s.handleDeleteServer))
	mux.HandleFunc("POST /api/servers/{id}/test", s.auth(s.handleTestServer))
	mux.HandleFunc("POST /api/servers/{id}/exec", s.auth(s.handleExecServer))
	mux.HandleFunc("POST /api/servers/{id}/deploy-key", s.auth(s.handleDeployKey))
	mux.HandleFunc("GET /ws/servers/{id}/terminal", s.handleTerminalWS)

	// 仓库
	mux.HandleFunc("GET /api/repos", s.auth(s.handleListRepos))
	mux.HandleFunc("POST /api/repos", s.auth(s.handleCreateRepo))
	mux.HandleFunc("PUT /api/repos/{id}", s.auth(s.handleUpdateRepo))
	mux.HandleFunc("DELETE /api/repos/{id}", s.auth(s.handleDeleteRepo))
	mux.HandleFunc("POST /api/repos/{id}/test", s.auth(s.handleTestRepo))

	// 项目
	mux.HandleFunc("GET /api/projects", s.auth(s.handleListProjects))
	mux.HandleFunc("POST /api/projects", s.auth(s.handleCreateProject))
	mux.HandleFunc("PUT /api/projects/{id}", s.auth(s.handleUpdateProject))
	mux.HandleFunc("DELETE /api/projects/{id}", s.auth(s.handleDeleteProject))
	mux.HandleFunc("POST /api/projects/{id}/deploy", s.auth(s.handleDeploy))
	mux.HandleFunc("POST /api/projects/{id}/cancel", s.auth(s.handleCancelDeploy))
	mux.HandleFunc("GET /api/projects/{id}/status", s.auth(s.handleProjectStatus))
	mux.HandleFunc("GET /api/projects/{id}/logs", s.auth(s.handleProjectLogs))
	mux.HandleFunc("GET /api/projects/{id}/logs/{file}", s.auth(s.handleProjectLogFile))
	mux.HandleFunc("POST /api/projects/{id}/rollback/{hash}", s.auth(s.handleRollback))
	mux.HandleFunc("GET /api/projects/{id}/webhook-events", s.auth(s.handleWebhookEvents))
	mux.HandleFunc("GET /ws/projects/{id}/logs", s.handleLogsWS)

	// 监控
	mux.HandleFunc("GET /api/stats/deploys", s.auth(s.handleDeployStats))
	mux.HandleFunc("GET /ws/monitor/{id}", s.handleMonitorWS)
	mux.HandleFunc("GET /ws/projects/{id}/applog", s.handleAppLogWS)

	// 模板
	mux.HandleFunc("GET /api/templates", s.auth(s.handleListTemplates))
	mux.HandleFunc("POST /api/templates", s.auth(s.handleCreateTemplate))
	mux.HandleFunc("PUT /api/templates/{id}", s.auth(s.handleUpdateTemplate))
	mux.HandleFunc("DELETE /api/templates/{id}", s.auth(s.handleDeleteTemplate))

	// Webhook（无需认证，靠签名校验）
	mux.HandleFunc("POST /webhook/{id}/{secret}", s.handleWebhook)

	// 静态前端（SPA）
	mux.Handle("/", s.staticHandler())

	return mux
}

// ---- 通用 helper ----

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func decode(r *http.Request, v interface{}) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(v)
}

// newID 生成形如 prefix-xxxxxxxx 的随机 ID。
func newID(prefix string) string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return prefix + "-" + hex.EncodeToString(b)
}

func newSecret() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "wh_" + hex.EncodeToString(b)
}
