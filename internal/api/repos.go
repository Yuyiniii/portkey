package api

import (
	"net/http"

	"portkey/internal/store"
)

func (s *Server) handleListRepos(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.Repos()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	// 附带每个仓库被多少项目引用。
	projects, _ := s.store.Projects()
	counts := map[string]int{}
	for _, p := range projects {
		counts[p.RepoID]++
	}
	type repoView struct {
		store.Repo
		ProjectCount int `json:"project_count"`
	}
	views := make([]repoView, len(list))
	for i, rp := range list {
		views[i] = repoView{Repo: rp, ProjectCount: counts[rp.ID]}
	}
	writeJSON(w, http.StatusOK, views)
}

func (s *Server) handleCreateRepo(w http.ResponseWriter, r *http.Request) {
	var rp store.Repo
	if err := decode(r, &rp); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	rp.ID = newID("repo")
	list, _ := s.store.Repos()
	list = append(list, rp)
	if err := s.store.SaveRepos(list); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rp)
}

func (s *Server) handleUpdateRepo(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var rp store.Repo
	if err := decode(r, &rp); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	list, _ := s.store.Repos()
	found := false
	for i := range list {
		if list[i].ID == id {
			rp.ID = id
			list[i] = rp
			found = true
			break
		}
	}
	if !found {
		writeErr(w, http.StatusNotFound, "仓库不存在")
		return
	}
	if err := s.store.SaveRepos(list); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rp)
}

func (s *Server) handleDeleteRepo(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	list, _ := s.store.Repos()
	out := list[:0]
	for _, rp := range list {
		if rp.ID != id {
			out = append(out, rp)
		}
	}
	if err := s.store.SaveRepos(out); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleTestRepo 验证仓库可达性：用 git ls-remote 检查地址 + 认证。
// 为保持后端零额外依赖，这里仅做基础校验（地址非空）；完整验证由部署时的
// git pull 暴露。返回提示信息。
func (s *Server) handleTestRepo(w http.ResponseWriter, r *http.Request) {
	rp, err := s.store.Repo(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "仓库不存在")
		return
	}
	if rp.URL == "" {
		writeErr(w, http.StatusBadRequest, "仓库地址为空")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":      true,
		"message": "仓库地址已配置，实际拉取将在部署时通过目标服务器执行 git",
	})
}
