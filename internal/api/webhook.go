package api

import (
	"crypto/subtle"
	"io"
	"net/http"

	"portkey/internal/webhook"
)

// handleWebhook 接收 Git 平台 push 事件，校验签名、分支、开关后触发部署。
// 每个判定结果都写入 webhookLog，供前端排查。
func (s *Server) handleWebhook(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	secret := r.PathValue("secret")

	proj, err := s.store.Project(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "项目不存在")
		return
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 5<<20))
	r.Body.Close()
	branch := webhook.Branch(body)

	// URL 中的 secret 必须匹配（第一道校验，恒定时间比较）。
	if proj.WebhookSecret == "" || subtle.ConstantTimeCompare([]byte(secret), []byte(proj.WebhookSecret)) != 1 {
		s.whLog.add(id, branch, "rejected_secret")
		writeErr(w, http.StatusForbidden, "secret 不匹配")
		return
	}
	if !proj.AutoDeploy {
		s.whLog.add(id, branch, "ignored_disabled")
		writeJSON(w, http.StatusOK, map[string]string{"status": "自动部署已关闭，忽略"})
		return
	}
	repo, err := s.store.Repo(proj.RepoID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "找不到关联仓库")
		return
	}
	// 平台签名校验（第二道）。
	if !webhook.Verify(repo.Platform, proj.WebhookSecret, r, body) {
		s.whLog.add(id, branch, "rejected_signature")
		writeErr(w, http.StatusForbidden, "签名校验失败")
		return
	}
	// 分支匹配（第三道）：与引擎分支解析一致（项目分支 → 仓库默认分支 → main），
	// 避免「项目分支留空时任意分支 push 都触发 main 部署」的不一致。
	matchBranch := proj.Branch
	if matchBranch == "" && !proj.SkipGitSync {
		matchBranch = repo.Branch
		if matchBranch == "" {
			matchBranch = "main"
		}
	}
	if branch != "" && matchBranch != "" && branch != matchBranch {
		s.whLog.add(id, branch, "ignored_branch")
		writeJSON(w, http.StatusOK, map[string]string{"status": "分支不匹配，忽略: " + branch})
		return
	}

	if err := s.engine.Trigger(id, "webhook"); err != nil {
		s.whLog.add(id, branch, "queue_full")
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	s.whLog.add(id, branch, "triggered")
	writeJSON(w, http.StatusOK, map[string]string{"status": "triggered"})
}

// handleWebhookEvents 返回项目最近的 webhook 事件（新→旧）。
func (s *Server) handleWebhookEvents(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.whLog.list(r.PathValue("id")))
}
