package api

import (
	"io"
	"net/http"

	"portkey/internal/webhook"
)

// handleWebhook 接收 Git 平台 push 事件，校验签名、分支、开关后触发部署。
func (s *Server) handleWebhook(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	secret := r.PathValue("secret")

	proj, err := s.store.Project(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "项目不存在")
		return
	}
	// URL 中的 secret 必须匹配（第一道校验）。
	if proj.WebhookSecret == "" || secret != proj.WebhookSecret {
		writeErr(w, http.StatusForbidden, "secret 不匹配")
		return
	}
	if !proj.AutoDeploy {
		writeJSON(w, http.StatusOK, map[string]string{"status": "自动部署已关闭，忽略"})
		return
	}

	body, _ := io.ReadAll(io.LimitReader(r.Body, 5<<20))
	r.Body.Close()

	repo, err := s.store.Repo(proj.RepoID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "找不到关联仓库")
		return
	}
	// 平台签名校验（第二道）。
	if !webhook.Verify(repo.Platform, proj.WebhookSecret, r, body) {
		writeErr(w, http.StatusForbidden, "签名校验失败")
		return
	}
	// 分支匹配（第三道）。
	if branch := webhook.Branch(body); branch != "" && proj.Branch != "" && branch != proj.Branch {
		writeJSON(w, http.StatusOK, map[string]string{"status": "分支不匹配，忽略: " + branch})
		return
	}

	if err := s.engine.Trigger(id, "webhook"); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "triggered"})
}
