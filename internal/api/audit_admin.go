package api

import (
	"aiagent_channelgo_mcp/internal/audit"
	"aiagent_channelgo_mcp/internal/message"
	"aiagent_channelgo_mcp/internal/project"
	"encoding/json"
	"net/http"
	"strconv"
)

func queryLimit(r *http.Request, def int) int {
	n, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || n < 1 {
		return def
	}
	return n
}

func (s *Server) auditQuery(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	q := r.URL.Query()
	items := s.audit.Query(audit.Filter{
		ProjectID: q.Get("project_id"), Actor: q.Get("actor"), KeyID: q.Get("key_id"),
		Action: q.Get("action"), Since: q.Get("since"), Until: q.Get("until"),
		Limit: queryLimit(r, 100),
	})
	ok(w, trace, map[string]any{"items": items, "count": len(items)})
}

func (s *Server) replay(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	q := r.URL.Query()
	pid := q.Get("project_id")
	if id := q.Get("message_id"); id != "" {
		if env := s.store.ByID(pid, id); env != nil {
			ok(w, trace, map[string]any{"items": []any{env}, "count": 1, "mode": "message"})
			return
		}
	}
	items, more := s.store.Query(pid, message.Filter{
		SessionID: q.Get("session_id"), Limit: queryLimit(r, 200), Order: "asc",
	})
	audits := s.audit.Query(audit.Filter{ProjectID: pid, Limit: queryLimit(r, 200)})
	ok(w, trace, map[string]any{"items": items, "count": len(items), "has_more": more,
		"audit": audits, "mode": "session"})
}

func (s *Server) actions(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	q := r.URL.Query()
	items, more := s.store.Query(q.Get("project_id"), message.Filter{
		Types: []string{"action"}, Limit: queryLimit(r, 100), Order: "desc", Domain: q.Get("domain"),
	})
	ok(w, trace, map[string]any{"items": items, "count": len(items), "has_more": more})
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	pid := r.URL.Query().Get("project_id")
	messages, _ := s.store.Query(pid, message.Filter{Limit: queryLimit(r, 50), Order: "desc"})
	audits := s.audit.Query(audit.Filter{ProjectID: pid, Limit: queryLimit(r, 50)})
	ok(w, trace, map[string]any{"messages": messages, "audits": audits})
}

func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	q := r.URL.Query()
	if q.Get("session_id") == "" {
		bad(w, trace, http.StatusBadRequest, "SESSION_REQUIRED", "session_id 必填", nil)
		return
	}
	items, more := s.store.Query(q.Get("project_id"), message.Filter{
		SessionID: q.Get("session_id"), Limit: queryLimit(r, 200), Order: "asc",
	})
	ok(w, trace, map[string]any{"items": items, "count": len(items), "has_more": more})
}

func (s *Server) projects(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	ok(w, trace, map[string]any{
		"current": "default", "items": s.projectReg.List(),
		"isolation": "字段隔离", "max_old_names": project.MaxOldNames,
	})
}

func (s *Server) createProject(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	if !requireRole(w, r, "admin") || !requireConfirm(r) {
		return
	}
	var req struct {
		Folder  string   `json:"folder"`
		Name    string   `json:"name"`
		Aliases []string `json:"aliases"`
	}
	_ = json.Unmarshal(bodyBytes(r), &req)
	p, err := s.projectReg.Create(req.Folder, req.Name, req.Aliases)
	if err != nil {
		bad(w, trace, statusOf(codeOf(err)), codeOf(err), err.Error(), nil)
		return
	}
	s.adminAudit(r, "project.create", map[string]any{"folder": p.Folder, "name": p.Name})
	ok(w, trace, p)
}

func (s *Server) renameProject(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	if !requireRole(w, r, "admin") || !requireConfirm(r) {
		return
	}
	var req struct {
		Identifier string `json:"identifier"`
		Name       string `json:"name"`
	}
	_ = json.Unmarshal(bodyBytes(r), &req)
	p, err := s.projectReg.Rename(req.Identifier, req.Name)
	if err != nil {
		bad(w, trace, statusOf(codeOf(err)), codeOf(err), err.Error(), nil)
		return
	}
	s.adminAudit(r, "project.rename", map[string]any{"folder": p.Folder, "name": p.Name, "old_names": p.OldNames})
	ok(w, trace, p)
}

func (s *Server) setProjectAliases(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	if !requireRole(w, r, "admin") || !requireConfirm(r) {
		return
	}
	var req struct {
		Identifier string   `json:"identifier"`
		Aliases    []string `json:"aliases"`
	}
	_ = json.Unmarshal(bodyBytes(r), &req)
	p, err := s.projectReg.SetAliases(req.Identifier, req.Aliases)
	if err != nil {
		bad(w, trace, statusOf(codeOf(err)), codeOf(err), err.Error(), nil)
		return
	}
	s.adminAudit(r, "project.aliases", map[string]any{"folder": p.Folder, "aliases": p.Aliases})
	ok(w, trace, p)
}
