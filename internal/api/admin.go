package api

import (
	"aiagent_channelgo_mcp/internal/audit"
	"aiagent_channelgo_mcp/internal/identity"
	"encoding/json"
	"net/http"
	"sort"
)

var adminUsers = map[string]struct {
	password, role, token string
}{
	"admin":    {"channelgo-admin", "admin", "channelgo-admin"},
	"ops":      {"channelgo-ops", "ops", "channelgo-ops"},
	"readonly": {"channelgo-readonly", "readonly", "channelgo-readonly"},
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	trace := newTrace()
	var req struct {
		User, Password string
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	u, found := adminUsers[req.User]
	if !found || u.password != req.Password {
		bad(w, trace, http.StatusUnauthorized, "ADMIN_LOGIN_FAILED", "用户名或口令错误", nil)
		return
	}
	ok(w, trace, map[string]any{"token": u.token, "role": u.role, "user": req.User})
}

func (s *Server) adminAudit(r *http.Request, action string, detail map[string]any) {
	operator, _ := r.Context().Value(ctxKeyOperator).(string)
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	_ = s.audit.Write(audit.Record{
		ProjectID: r.URL.Query().Get("project_id"), Action: action,
		Actor:   identity.Triple{VendorID: "workbuddy", AgentName: operator, KeyID: "ADMIN"},
		TraceID: trace, SourceIP: remoteIP(r), Detail: detail,
	})
}

func (s *Server) summary(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	stats := s.bus.Stats()
	pending := 0
	for _, c := range s.mem.Conflicts(r.URL.Query().Get("project_id")) {
		if c.Status == "pending" {
			pending++
		}
	}
	health := "正常"
	if stats["dropped"].(uint64) > 0 || pending > 0 {
		health = "降级"
	}
	ok(w, trace, map[string]any{
		"health": health, "online_agents": len(s.bus.AgentNames()),
		"active_domains": len(s.domains()), "metrics": stats,
		"pending_conflicts": pending,
		"violations":        len(s.audit.Violations(r.URL.Query().Get("project_id"))),
		"hints":             s.hints.Stats(), "hints_version": s.hints.Version(),
	})
}

func (s *Server) domains() map[string]bool {
	out := map[string]bool{}
	for _, rec := range s.keys.List() {
		if rec.Status == "active" {
			out[rec.Domain] = true
		}
	}
	return out
}

func (s *Server) projects(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	set := map[string]bool{"default": true}
	for _, rec := range s.keys.List() {
		for _, p := range rec.Projects {
			set[p] = true
		}
	}
	list := make([]string, 0, len(set))
	for p := range set {
		list = append(list, p)
	}
	sort.Strings(list)
	ok(w, trace, map[string]any{"current": "default", "items": list, "isolation": "字段隔离"})
}

func (s *Server) listKeys(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	keys := s.keys.List()
	registered := map[string]bool{}
	for _, a := range s.bus.AgentNames() {
		registered[a] = true
	}
	out := make([]any, 0, len(keys))
	for _, k := range keys {
		out = append(out, map[string]any{
			"id": k.ID, "name": k.Name, "vendor_id": k.VendorID, "agent_name": k.AgentName,
			"domain": k.Domain, "projects": k.Projects, "status": k.Status,
			"masked": "****" + k.LastFour, "connected": registered[k.AgentName] && k.Status == "active",
			"rate_per_sec": k.RatePerSec, "created_at": k.CreatedAt,
		})
	}
	ok(w, trace, map[string]any{"items": out})
}

func (s *Server) issueKey(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	if !requireRole(w, r, "admin", "ops") || !requireConfirm(r) {
		return
	}
	var req identity.IssueRequest
	_ = json.Unmarshal(bodyBytes(r), &req)
	if req.Domain == "" {
		req.Domain = "default"
	}
	if req.MaxConcurrent < 1 {
		req.MaxConcurrent = 8
	}
	if req.RatePerSec < 1 {
		req.RatePerSec = 100
	}
	secret, rec, err := s.keys.Issue(req)
	if err != nil {
		bad(w, trace, http.StatusBadRequest, codeOf(err), err.Error(), nil)
		return
	}
	s.adminAudit(r, "key.issue", map[string]any{"key_id": rec.ID})
	ok(w, trace, map[string]any{"key_id": rec.ID, "secret": secret, "record": rec, "warning": "明文仅展示一次"})
}

func (s *Server) changeKeyStatus(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	if !requireRole(w, r, "admin", "ops") || !requireConfirm(r) {
		return
	}
	var req struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	_ = json.Unmarshal(bodyBytes(r), &req)
	if err := s.keys.SetStatus(req.ID, req.Status); err != nil {
		bad(w, trace, http.StatusBadRequest, codeOf(err), err.Error(), nil)
		return
	}
	if req.Status != "active" {
		for _, rec := range s.keys.List() {
			if rec.ID == req.ID {
				s.bus.Unregister(rec.AgentName)
			}
		}
	}
	s.adminAudit(r, "key.status", map[string]any{"key_id": req.ID, "status": req.Status})
	ok(w, trace, map[string]any{"key_id": req.ID, "status": req.Status})
}

func (s *Server) rotateKey(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	if !requireRole(w, r, "admin", "ops") || !requireConfirm(r) {
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(bodyBytes(r), &req)
	secret, err := s.keys.Rotate(req.ID)
	if err != nil {
		bad(w, trace, http.StatusBadRequest, codeOf(err), err.Error(), nil)
		return
	}
	s.adminAudit(r, "key.rotate", map[string]any{"key_id": req.ID})
	ok(w, trace, map[string]any{"key_id": req.ID, "secret": secret, "warning": "明文仅展示一次"})
}

func (s *Server) listAgents(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	registered := map[string]bool{}
	for _, a := range s.bus.AgentNames() {
		registered[a] = true
	}
	out := []any{}
	for _, k := range s.keys.List() {
		out = append(out, map[string]any{
			"name": k.AgentName, "vendor": k.VendorID, "domain": k.Domain,
			"key_id": k.ID, "connected": registered[k.AgentName] && k.Status == "active",
			"last_heartbeat": k.CreatedAt, "paused": s.bus.IsPaused(k.AgentName),
		})
	}
	ok(w, trace, map[string]any{"items": out})
}

func (s *Server) violations(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	pid := r.URL.Query().Get("project_id")
	ok(w, trace, map[string]any{
		"counts": s.audit.ViolationCounts(pid), "items": s.audit.Violations(pid),
		"discipline": s.readDiscipline(),
	})
}

func (s *Server) channelControl(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	if !requireRole(w, r, "admin", "ops") || !requireConfirm(r) {
		return
	}
	var req struct {
		Agent  string `json:"agent"`
		Paused bool   `json:"paused"`
	}
	_ = json.Unmarshal(bodyBytes(r), &req)
	s.bus.SetPaused(req.Agent, req.Paused)
	s.adminAudit(r, "channel.control", map[string]any{"agent": req.Agent, "paused": req.Paused})
	ok(w, trace, map[string]any{"agent": req.Agent, "paused": req.Paused})
}
