package api

import (
	"aiagent_channelgo_mcp/internal/audit"
	"aiagent_channelgo_mcp/internal/identity"
	"aiagent_channelgo_mcp/internal/memory"
	"aiagent_channelgo_mcp/internal/message"
	"aiagent_channelgo_mcp/internal/project"
	"aiagent_channelgo_mcp/internal/room"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"time"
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

type logEntry struct {
	At      string `json:"at"`
	Level   string `json:"level"`
	Source  string `json:"source"`
	Message string `json:"message"`
}

// logs 把系统日志、审计、违规与消息事件合并为一个日志窗口。
func (s *Server) logConsole(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	pid := r.URL.Query().Get("project_id")
	limit := queryLimit(r, 200)
	out := []logEntry{}
	for _, line := range s.logs.Latest(limit) {
		out = append(out, logEntry{line.At, line.Level, line.Source, line.Message})
	}
	for _, a := range s.audit.Query(audit.Filter{ProjectID: pid, Limit: limit}) {
		detail, _ := json.Marshal(a.Detail)
		out = append(out, logEntry{a.At, "info", "audit:" + a.Action,
			a.Actor.VendorID + "/" + a.Actor.AgentName + " " + string(detail)})
	}
	for _, v := range s.audit.Violations(pid) {
		out = append(out, logEntry{v.At, "warn", "violation:" + v.Code,
			v.Actor.VendorID + "/" + v.Actor.AgentName})
	}
	messages, _ := s.store.Query(pid, message.Filter{Limit: limit, Order: "desc"})
	for _, env := range messages {
		out = append(out, logEntry{env.AcceptedAt, "info", "message:" + env.Type,
			env.Sender.VendorID + "/" + env.Sender.AgentName + " session=" + env.SessionID})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At > out[j].At })
	if len(out) > limit {
		out = out[:limit]
	}
	ok(w, trace, map[string]any{"items": out, "count": len(out), "server_ts": time.Now().UTC().Format(time.RFC3339)})
}

// Response 是统一响应封装（FR-H5）。
type Response struct {
	OK      bool   `json:"ok"`
	Code    string `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
	TraceID string `json:"trace_id"`
}

func writeJSON(w http.ResponseWriter, status int, r Response) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(r)
}

func ok(w http.ResponseWriter, trace string, data any) {
	writeJSON(w, http.StatusOK, Response{OK: true, Code: "OK", Message: "success", Data: data, TraceID: trace})
}

func bad(w http.ResponseWriter, trace string, status int, code, msg string, data any) {
	writeJSON(w, status, Response{OK: false, Code: code, Message: msg, Data: data, TraceID: trace})
}

// codeOf 从各模块错误中提取对外错误码。
func codeOf(err error) string {
	switch e := err.(type) {
	case *identity.Error:
		return e.Code
	case *project.Error:
		return e.Code
	case *message.Error:
		return e.Code
	case *memory.Error:
		return e.Code
	case *room.Error:
		return e.Code
	}
	return "INTERNAL_ERROR"
}

func statusOf(code string) int {
	switch code {
	case "IDENTITY_MISSING", "IDENTITY_MISMATCH", "KEY_MISSING", "KEY_INVALID", "PROJECT_MISSING",
		"PROJECT_MISMATCH", "PROJECT_FORBIDDEN", "BROADCAST_SCOPE_REQUIRED", "DELIVERY_INVALID",
		"MESSAGE_INVALID", "PULL_LIMIT_REQUIRED", "REPLAY_WINDOW_TOO_LARGE", "IDEMPOTENCY_KEY_REQUIRED",
		"MEMORY_METADATA_REQUIRED", "DECISION_METADATA_REQUIRED", "PROJECT_FOLDER_INVALID",
		"PROJECT_LABEL_INVALID", "PROJECT_CONFLICT", "PROJECT_NO_CHANGE", "CHANGE_TICKET_REQUIRED",
		"CHANGE_TICKET_INVALID", "CHANGE_TICKET_EXPIRED", "CHANGE_TICKET_USED", "CHANGE_TICKET_MISMATCH",
		"CHANGE_ACTION_INVALID", "MAJOR_CHANGE_CONFIRM_REQUIRED", "CONFIRM_REQUIRED",
		"ROOM_ID_INVALID", "ROOM_CONFLICT", "ROOM_NO_CHANGE", "ROOM_REQUIRED", "ROOM_LIMIT_REACHED",
		"KEY_ISSUE_INVALID", "KEY_CONFLICT", "KEY_SECRET_INVALID", "KEY_STATUS_INVALID", "KEY_NO_CHANGE",
		"KEY_SECRET_MISMATCH", "GIT_FOLDER_REQUIRED", "GIT_COMMIT_REQUIRED", "GIT_DIFF_FAILED":
		return http.StatusBadRequest
	case "KEY_FROZEN", "KEY_REVOKED", "PROJECT_INVALID", "MEMORY_CONFLICT", "MEMORY_FROZEN", "ROOM_FORBIDDEN":
		return http.StatusForbidden
	case "KEY_NOT_FOUND", "CONFLICT_NOT_FOUND", "MEMORY_FACT_NOT_FOUND", "PROJECT_NOT_FOUND", "ROOM_NOT_FOUND",
		"GIT_REPO_UNAVAILABLE", "GIT_COMMIT_UNAVAILABLE":
		return http.StatusNotFound
	}
	return http.StatusInternalServerError
}
