package api

import (
	"aiagent_channelgo_mcp/internal/audit"
	"aiagent_channelgo_mcp/internal/catalog"
	"aiagent_channelgo_mcp/internal/hints"
	"aiagent_channelgo_mcp/internal/identity"
	"aiagent_channelgo_mcp/internal/message"
	"aiagent_channelgo_mcp/internal/project"
	"aiagent_channelgo_mcp/internal/prompt"
	"encoding/json"
	"net/http"
	"strconv"
	"time"
)

func agentCtx(r *http.Request) (*identity.KeyRecord, string, identity.Triple, hints.Switch, string) {
	rec, _ := r.Context().Value(ctxKeyRecord).(*identity.KeyRecord)
	pid, _ := r.Context().Value(ctxKeyProject).(string)
	triple, _ := r.Context().Value(ctxKeyTriple).(identity.Triple)
	sw, _ := r.Context().Value(ctxKeySwitch).(hints.Switch)
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	return rec, pid, triple, sw, trace
}

func hintMode(r *http.Request) string {
	if r.Header.Get("X-Hints-Mode") == "brief" {
		return "brief"
	}
	return "full"
}

// withHints 仅在提示非空时下发 data.hints；版本号始终回显。
func (s *Server) withHints(r *http.Request, data map[string]any, sw hints.Switch, mode string, scenes ...string) map[string]any {
	if data == nil {
		data = map[string]any{}
	}
	if h := s.hints.Bundle(sw, mode, scenes...); len(h) > 0 {
		data["hints"] = h
	}
	data["hints_version"] = s.hints.Version()
	if p, ok := r.Context().Value(ctxKeyProjectInfo).(*project.Project); ok {
		oldUsed, _ := r.Context().Value(ctxKeyOldProject).(bool)
		used := r.Header.Get("X-Project-Id")
		if used == "" {
			used = bodyProject(bodyBytes(r))
		}
		if notice := project.NoticeOf(p, used, oldUsed); notice != nil {
			data["project_notice"] = notice
		}
	}
	return data
}

func (s *Server) hello(w http.ResponseWriter, r *http.Request) {
	rec, pid, triple, sw, trace := agentCtx(r)
	s.hints.RecordDisabled(sw)
	data := map[string]any{
		"project_id":    pid,
		"identity":      triple,
		"domain":        rec.Domain,
		"message_types": []string{"task_request", "task_reply", "status", "task_done", "task_failed"},
		"delivery":      map[string]any{"modes": []string{"broadcast", "direct"}, "scopes": []string{"domain", "topic", "agents"}},
		"visibility":    map[string]any{"default": "domain", "private": "仅自己与目标可见"},
		"changes":       map[string]any{"list": "/v1/git/changes", "detail": "/v1/git/commit?hash=<hash>&all=1"},
	}
	// 系统提示词：告知 Agent 本软件如何接入与使用；用真实 key 与监听地址渲染，始终下发。
	// 这是接入必读说明，与场景化的 data.hints 分开，不受 X-SysPrompt 关闭影响。
	if body, _ := s.cat.SystemPromptText(); body != "" {
		data["system_prompt"] = catalog.Render(body, prompt.Vars(s.promptInput(*rec, "", baseURL(r))))
	}
	data = s.withHints(r, data, sw, hintMode(r), "handshake", "session", "project")
	_ = s.audit.Write(audit.Record{ProjectID: pid, Action: "handshake", Actor: triple, TraceID: trace, SourceIP: remoteIP(r)})
	ok(w, trace, data)
}

func (s *Server) send(w http.ResponseWriter, r *http.Request) {
	rec, pid, triple, sw, trace := agentCtx(r)
	var req message.SendRequest
	if err := json.Unmarshal(bodyBytes(r), &req); err != nil {
		s.reject(w, r, trace, sw, &message.Error{Code: "MESSAGE_INVALID", Message: "请求体不是合法 JSON"})
		return
	}
	req.ProjectID = pid
	idem := r.Header.Get("Idempotency-Key")
	if idem == "" {
		s.reject(w, r, trace, sw, &message.Error{Code: "IDEMPOTENCY_KEY_REQUIRED", Message: "发送请求必须带 Idempotency-Key"})
		return
	}
	if err := message.Validate(&req); err != nil {
		s.reject(w, r, trace, sw, err)
		return
	}
	if err := s.allowRoom(rec, req.Message.SessionID); err != nil {
		s.reject(w, r, trace, sw, err)
		return
	}
	s.rooms.Ensure(pid, req.Message.SessionID)
	s.hints.RecordDisabled(sw)
	env := &message.Envelope{
		ProjectID: pid, Domain: rec.Domain, Kind: "message", PrincipalType: "agent",
		Sender: triple, Delivery: req.Delivery, Type: req.Message.Type,
		SessionID: req.Message.SessionID, Seq: req.Message.Seq, TS: req.Message.TS,
		Payload: req.Message.Payload, Visibility: req.Visibility,
	}
	saved, err := s.bus.Deliver(env, idem)
	if err != nil {
		bad(w, trace, http.StatusInternalServerError, "DELIVERY_FAILED", err.Error(), nil)
		return
	}
	_ = s.audit.Write(audit.Record{ProjectID: pid, Action: "message.send", Actor: triple, TraceID: trace,
		SourceIP: remoteIP(r), Detail: map[string]any{"message_id": saved.MessageID, "type": saved.Type, "session_id": saved.SessionID}})
	ok(w, trace, s.withHints(r, map[string]any{
		"message_id": saved.MessageID, "accepted_at": saved.AcceptedAt,
		"delivery": saved.Delivery, "visible_to": saved.VisibleTo,
	}, sw, hintMode(r), "session", "send", "project"))
}

type pullRequest struct {
	ProjectID string `json:"project_id"`
	Filter    struct {
		Domain    string   `json:"domain"`
		SessionID string   `json:"session_id"`
		Types     []string `json:"types"`
		Agents    []string `json:"agents"`
		SinceTS   string   `json:"since_ts"`
		AfterSeq  int64    `json:"after_seq"`
	} `json:"filter"`
	Limit          int    `json:"limit"`
	Order          string `json:"order"`
	IncludePrivate bool   `json:"include_private"`
	Detail         string `json:"detail"`
}

func (s *Server) pull(w http.ResponseWriter, r *http.Request) {
	rec, pid, triple, sw, trace := agentCtx(r)
	var req pullRequest
	if err := json.Unmarshal(bodyBytes(r), &req); err != nil {
		s.reject(w, r, trace, sw, &message.Error{Code: "MESSAGE_INVALID", Message: "请求体不是合法 JSON"})
		return
	}
	if req.Limit <= 0 {
		s.reject(w, r, trace, sw, &message.Error{Code: "PULL_LIMIT_REQUIRED", Message: "limit 必填"})
		return
	}
	if req.Limit > s.cfg.MaxPullLimit {
		s.reject(w, r, trace, sw, &message.Error{Code: "REPLAY_WINDOW_TOO_LARGE", Message: "limit 超过服务端上限"})
		return
	}
	if err := s.allowRoom(rec, req.Filter.SessionID); err != nil {
		s.reject(w, r, trace, sw, err)
		return
	}
	s.hints.RecordDisabled(sw)
	f := message.Filter{
		Domain: req.Filter.Domain, SessionID: req.Filter.SessionID, Types: req.Filter.Types,
		Agents: req.Filter.Agents, SinceTS: req.Filter.SinceTS, AfterSeq: req.Filter.AfterSeq,
		Limit: req.Limit, Order: req.Order, IncludePrivate: req.IncludePrivate,
		Detail: req.Detail, ViewerAgent: triple.AgentName,
	}
	items, more := s.store.Query(pid, f)
	out := make([]any, 0, len(items))
	var next *int64
	for _, env := range items {
		out = append(out, envelopeView(env, f.Detail))
		cursor := env.Cursor
		next = &cursor
	}
	_ = s.audit.Write(audit.Record{ProjectID: pid, Action: "message.pull", Actor: triple, TraceID: trace,
		SourceIP: remoteIP(r), Detail: map[string]any{"count": len(out), "limit": req.Limit, "after_seq": req.Filter.AfterSeq}})
	ok(w, trace, s.withHints(r, map[string]any{
		"items": out, "count": len(out), "next_cursor": next, "has_more": more,
		"window":    map[string]any{"limit": req.Limit, "max": s.cfg.MaxPullLimit},
		"server_ts": time.Now().UTC().Format(time.RFC3339),
	}, sw, hintMode(r), "pull", "project"))
}

func envelopeView(env *message.Envelope, detail string) any {
	if detail != "meta" {
		return env
	}
	cp := *env
	cp.Payload = nil
	return &cp
}

func (s *Server) subscribe(w http.ResponseWriter, r *http.Request) {
	rec, pid, _, _, trace := agentCtx(r)
	domain := r.URL.Query().Get("domain")
	if domain == "" {
		domain = rec.Domain
	}
	after, _ := strconv.ParseInt(r.URL.Query().Get("after_seq"), 10, 64)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit < 1 || limit > s.cfg.MaxPullLimit {
		limit = 50
	}
	flusher, okFlush := w.(http.Flusher)
	if !okFlush {
		bad(w, trace, http.StatusInternalServerError, "SSE_UNSUPPORTED", "当前响应不支持流式推送", nil)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Trace-Id", trace)
	ch, unsubscribe := s.bus.Subscribe(pid, domain)
	defer unsubscribe()
	replay, _ := s.store.Query(pid, message.Filter{Domain: domain, AfterSeq: after, Limit: limit, Order: "asc"})
	for _, env := range replay {
		writeSSE(w, env)
	}
	flusher.Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case env := <-ch:
			if env.Cursor <= after || env.Domain != domain {
				continue
			}
			writeSSE(w, env)
			flusher.Flush()
		}
	}
}

func writeSSE(w http.ResponseWriter, env *message.Envelope) {
	b, _ := json.Marshal(env)
	_, _ = w.Write([]byte("data: "))
	_, _ = w.Write(b)
	_, _ = w.Write([]byte("\n\n"))
}

func (s *Server) agentSubscribe(w http.ResponseWriter, r *http.Request) {
	rec, _, _, _, trace := agentCtx(r)
	var req struct {
		Topic string `json:"topic"`
	}
	_ = json.Unmarshal(bodyBytes(r), &req)
	if req.Topic == "" {
		bad(w, trace, http.StatusBadRequest, "TOPIC_REQUIRED", "topic 必填", nil)
		return
	}
	s.bus.SubscribeTopic(rec.AgentName, req.Topic)
	ok(w, trace, map[string]any{"agent": rec.AgentName, "topic": req.Topic})
}
func (s *Server) humanSay(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	if !requireRole(w, r, "admin", "ops") || !requireConfirmWrite(w, r) {
		return
	}
	operator, _ := r.Context().Value(ctxKeyOperator).(string)
	var req struct {
		ProjectID string `json:"project_id"`
		SessionID string `json:"session_id"`
		Text      string `json:"text"`
		Target    string `json:"target"`
	}
	_ = json.Unmarshal(bodyBytes(r), &req)
	if req.ProjectID == "" {
		req.ProjectID = "default"
	}
	if req.SessionID == "" || req.Text == "" {
		bad(w, trace, http.StatusBadRequest, "HUMAN_MESSAGE_INVALID", "session_id 与 text 必填", nil)
		return
	}
	s.rooms.Ensure(req.ProjectID, req.SessionID)
	seq := nextSeq(s.store, req.ProjectID, req.SessionID)
	delivery := message.Delivery{Mode: "broadcast", Scope: "domain"}
	if req.Target != "" {
		delivery = message.Delivery{Mode: "direct", Scope: "agents", Target: message.Target{Agents: []string{req.Target}}}
	}
	env := &message.Envelope{
		ProjectID: req.ProjectID, Domain: "default", Kind: "message", PrincipalType: "human",
		Sender:   identity.Triple{VendorID: "human", AgentName: operator, KeyID: "HUMAN-" + operator},
		Delivery: delivery, Type: "human", SessionID: req.SessionID, Seq: seq,
		TS: time.Now().UTC().Format(time.RFC3339), Visibility: "domain",
		Payload: map[string]any{"text": req.Text},
	}
	saved, err := s.bus.Deliver(env, "human-"+trace)
	if err != nil {
		bad(w, trace, http.StatusInternalServerError, "DELIVERY_FAILED", err.Error(), nil)
		return
	}
	_ = s.audit.Write(audit.Record{ProjectID: req.ProjectID, Action: "human.say", Actor: env.Sender,
		TraceID: trace, SourceIP: remoteIP(r), Detail: map[string]any{"message_id": saved.MessageID, "session_id": req.SessionID}})
	ok(w, trace, saved)
}

func nextSeq(store *message.Store, projectID, sessionID string) int64 {
	items, _ := store.Query(projectID, message.Filter{SessionID: sessionID, Limit: 200, Order: "desc"})
	var max int64
	for _, env := range items {
		if env.Seq > max {
			max = env.Seq
		}
	}
	return max + 1
}
