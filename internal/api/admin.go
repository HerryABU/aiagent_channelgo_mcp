package api

import (
	"aiagent_channelgo_mcp/internal/audit"
	"aiagent_channelgo_mcp/internal/gitstat"
	"aiagent_channelgo_mcp/internal/identity"
	"encoding/json"
	"net/http"
	"os"
	"time"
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
	if !requireRole(w, r, "admin", "ops") || !requireConfirmWrite(w, r) {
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

// overview 汇总首页数据：项目清单、房间/会话/消息/接入计数，以及仓库 git 增删。
func (s *Server) overview(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	wd, wdErr := os.Getwd()
	keys := s.keys.List()
	agents := map[string]bool{}
	totals := map[string]int{"projects": 0, "rooms": 0, "sessions": 0, "messages": 0, "keys": 0}
	items := make([]map[string]any, 0, len(keys)+1)

	for _, p := range s.projectReg.List() {
		sessions := s.store.Sessions(p.Folder)
		messages, last := 0, ""
		for _, st := range sessions {
			messages += st.Count
			if st.LastAt > last {
				last = st.LastAt
			}
		}
		rooms := len(s.rooms.List(p.Folder))
		projectKeys := 0
		for _, k := range keys {
			if k.Status != "active" || !containsStr(k.Projects, p.Folder) {
				continue
			}
			projectKeys++
			agents[k.AgentName] = true
		}
		stat := gitstat.CachedResolve(s.gitTarget(p))
		items = append(items, map[string]any{
			"folder": p.Folder, "name": p.Name, "aliases": p.Aliases, "old_names": p.OldNames,
			"created_at": p.CreatedAt, "rooms": rooms, "sessions": len(sessions),
			"messages": messages, "keys": projectKeys, "last_at": last, "git": stat,
			"git_bound": s.gitb.Get(p.Folder),
		})
		totals["projects"]++
		totals["rooms"] += rooms
		totals["sessions"] += len(sessions)
		totals["messages"] += messages
		totals["keys"] += projectKeys
	}

	repo := gitstat.Stat{Error: "工作目录不可用"}
	if wdErr == nil {
		repo = gitstat.Cached(wd, "", gitLimit(s.cfg))
		repo.Source = gitstat.SourceCwd
		repo.Path = wd
	}
	totals["agents"] = len(agents)
	ok(w, trace, map[string]any{
		"totals": totals, "items": items, "git": repo,
		"generated_at": time.Now().Format(time.RFC3339),
	})
}

func containsStr(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}
