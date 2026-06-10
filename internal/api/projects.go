package api

import (
	"net/http"

	"portkey/internal/deploy"
	"portkey/internal/store"
)

func (s *Server) handleListProjects(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.Projects()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	type projectView struct {
		store.Project
		Status deploy.DeployStatus `json:"status"`
	}
	views := make([]projectView, len(list))
	for i, p := range list {
		views[i] = projectView{Project: p, Status: s.engine.Status(p.ID)}
	}
	writeJSON(w, http.StatusOK, views)
}

func (s *Server) handleCreateProject(w http.ResponseWriter, r *http.Request) {
	var p store.Project
	if err := decode(r, &p); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	p.ID = newID("proj")
	if p.WebhookSecret == "" {
		p.WebhookSecret = newSecret()
	}
	if p.Timeout == 0 {
		p.Timeout = s.cfg.Deploy.DefaultTimeout
	}
	list, _ := s.store.Projects()
	list = append(list, p)
	if err := s.store.SaveProjects(list); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleUpdateProject(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var p store.Project
	if err := decode(r, &p); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	list, _ := s.store.Projects()
	found := false
	for i := range list {
		if list[i].ID == id {
			p.ID = id
			if p.WebhookSecret == "" {
				p.WebhookSecret = list[i].WebhookSecret // 保留原 secret
			}
			list[i] = p
			found = true
			break
		}
	}
	if !found {
		writeErr(w, http.StatusNotFound, "项目不存在")
		return
	}
	if err := s.store.SaveProjects(list); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleDeleteProject(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	list, _ := s.store.Projects()
	out := list[:0]
	for _, p := range list {
		if p.ID != id {
			out = append(out, p)
		}
	}
	if err := s.store.SaveProjects(out); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleDeploy(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.store.Project(id); err != nil {
		writeErr(w, http.StatusNotFound, "项目不存在")
		return
	}
	if err := s.engine.Trigger(id, "manual"); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "triggered"})
}

func (s *Server) handleProjectStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.engine.Status(r.PathValue("id")))
}

func (s *Server) handleProjectLogs(w http.ResponseWriter, r *http.Request) {
	recs, err := s.engine.History(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"history":        recs,
		"recent_commits": s.engine.RecentCommits(r.PathValue("id")),
	})
}

func (s *Server) handleProjectLogFile(w http.ResponseWriter, r *http.Request) {
	content, err := s.engine.LogContent(r.PathValue("id"), r.PathValue("file"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "日志不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"content": content})
}

func (s *Server) handleCancelDeploy(w http.ResponseWriter, r *http.Request) {
	if err := s.engine.Cancel(r.PathValue("id")); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "canceled"})
}

func (s *Server) handleRollback(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	proj, err := s.store.Project(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "项目不存在")
		return
	}
	if proj.SkipGitSync {
		writeErr(w, http.StatusBadRequest, "该项目已关闭 git 同步，不支持回滚")
		return
	}
	hash := r.PathValue("hash")
	if !deploy.CommitHashRe.MatchString(hash) {
		writeErr(w, http.StatusBadRequest, "无效的 commit hash")
		return
	}
	if err := s.engine.Rollback(id, hash); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "triggered"})
}
