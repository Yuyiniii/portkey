package api

import (
	"net/http"

	"portkey/internal/store"
)

func (s *Server) handleListTemplates(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.Templates()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleCreateTemplate(w http.ResponseWriter, r *http.Request) {
	var t store.Template
	if err := decode(r, &t); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	t.ID = newID("tpl")
	t.Builtin = false // 用户模板永远不是内置
	list, _ := s.store.Templates()
	list = append(list, t)
	if err := s.store.SaveTemplates(list); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) handleUpdateTemplate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var t store.Template
	if err := decode(r, &t); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	list, _ := s.store.Templates()
	found := false
	for i := range list {
		if list[i].ID == id {
			if list[i].Builtin {
				writeErr(w, http.StatusForbidden, "内置模板不可修改")
				return
			}
			t.ID = id
			t.Builtin = false
			list[i] = t
			found = true
			break
		}
	}
	if !found {
		writeErr(w, http.StatusNotFound, "模板不存在")
		return
	}
	if err := s.store.SaveTemplates(list); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) handleDeleteTemplate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	list, _ := s.store.Templates()
	out := make([]store.Template, 0, len(list))
	found := false
	for _, t := range list {
		if t.ID == id {
			if t.Builtin {
				writeErr(w, http.StatusForbidden, "内置模板不可删除")
				return
			}
			found = true
			continue
		}
		out = append(out, t)
	}
	if !found {
		writeErr(w, http.StatusNotFound, "模板不存在")
		return
	}
	if err := s.store.SaveTemplates(out); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
