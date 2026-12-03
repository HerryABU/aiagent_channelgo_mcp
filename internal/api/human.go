package api

import (
	"aiagent_channelgo_mcp/internal/audit"
	"aiagent_channelgo_mcp/internal/identity"
	"aiagent_channelgo_mcp/internal/message"
	"encoding/json"
	"net/http"
	"time"
)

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
