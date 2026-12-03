package api

import (
	"aiagent_channelgo_mcp/internal/hints"
	"aiagent_channelgo_mcp/internal/memory"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
)

func (s *Server) readDiscipline() map[string]any {
	b, err := os.ReadFile(filepath.Join(s.cfg.DataDir, "discipline-report.json"))
	if err != nil {
		return map[string]any{"passed": true, "issues": []any{}}
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		return map[string]any{"passed": false, "issues": []any{}}
	}
	return out
}

func (s *Server) disciplineReport(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	ok(w, trace, s.readDiscipline())
}

func (s *Server) listMemory(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	entries, err := s.mem.List(r.URL.Query().Get("project_id"))
	if err != nil {
		bad(w, trace, http.StatusInternalServerError, "MEMORY_READ_FAILED", err.Error(), nil)
		return
	}
	ok(w, trace, map[string]any{
		"items": entries, "index": s.mem.Index(), "hints": s.hints.Bundle(hints.ParseSwitch(http.Header{}), "brief", "memory"),
	})
}

func (s *Server) readMemory(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	entry, err := s.mem.Read(r.URL.Query().Get("project_id"), r.URL.Query().Get("file"))
	if err != nil {
		bad(w, trace, http.StatusInternalServerError, "MEMORY_READ_FAILED", err.Error(), nil)
		return
	}
	ok(w, trace, entry)
}

type memoryWriteBody struct {
	ProjectID       string            `json:"project_id"`
	File            string            `json:"file"`
	FactID          string            `json:"fact_id"`
	Content         string            `json:"content"`
	ExpectedVersion int               `json:"expected_version"`
	VendorID        string            `json:"vendor_id"`
	AgentName       string            `json:"agent_name"`
	Commit          string            `json:"commit"`
	Visibility      memory.Visibility `json:"visibility"`
}

func (s *Server) writeMemory(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	if !requireRole(w, r, "admin") || !requireConfirmWrite(w, r) {
		return
	}
	var body memoryWriteBody
	_ = json.Unmarshal(bodyBytes(r), &body)
	if body.ProjectID == "" {
		body.ProjectID = "default"
	}
	fact, err := s.mem.Write(memory.WriteRequest{
		ProjectID: body.ProjectID, File: body.File, FactID: body.FactID, Content: body.Content,
		ExpectedVersion: body.ExpectedVersion, VendorID: body.VendorID, AgentName: body.AgentName,
		Commit: body.Commit, Visibility: body.Visibility,
	})
	if err != nil {
		bad(w, trace, statusOf(codeOf(err)), codeOf(err), err.Error(), map[string]any{
			"hints": s.hints.WithError(map[string]string{}, codeOf(err)),
		})
		return
	}
	s.adminAudit(r, "memory.write", map[string]any{"file": body.File, "fact_id": body.FactID, "version": fact.Version})
	ok(w, trace, fact)
}

func (s *Server) memoryStatus(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	if !requireRole(w, r, "admin") || !requireConfirmWrite(w, r) {
		return
	}
	var req struct {
		ProjectID string `json:"project_id"`
		File      string `json:"file"`
		FactID    string `json:"fact_id"`
		Status    string `json:"status"`
	}
	_ = json.Unmarshal(bodyBytes(r), &req)
	if err := s.mem.SetStatus(req.ProjectID, req.File, req.FactID, req.Status); err != nil {
		bad(w, trace, http.StatusBadRequest, codeOf(err), err.Error(), nil)
		return
	}
	s.adminAudit(r, "memory.status", map[string]any{"file": req.File, "fact_id": req.FactID, "status": req.Status})
	ok(w, trace, map[string]any{"status": req.Status})
}

func (s *Server) memoryVisibility(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	if !requireRole(w, r, "admin") || !requireConfirmWrite(w, r) {
		return
	}
	var req struct {
		ProjectID  string            `json:"project_id"`
		File       string            `json:"file"`
		FactID     string            `json:"fact_id"`
		Visibility memory.Visibility `json:"visibility"`
	}
	_ = json.Unmarshal(bodyBytes(r), &req)
	if err := s.mem.SetVisibility(req.ProjectID, req.File, req.FactID, req.Visibility); err != nil {
		bad(w, trace, http.StatusBadRequest, codeOf(err), err.Error(), nil)
		return
	}
	s.adminAudit(r, "memory.visibility", map[string]any{"file": req.File, "fact_id": req.FactID})
	ok(w, trace, map[string]any{"visibility": req.Visibility})
}

func (s *Server) listConflicts(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	ok(w, trace, map[string]any{"items": s.mem.Conflicts(r.URL.Query().Get("project_id"))})
}

func (s *Server) decideConflict(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	if !requireRole(w, r, "admin") || !requireConfirmWrite(w, r) {
		return
	}
	operator, _ := r.Context().Value(ctxKeyOperator).(string)
	var req struct {
		ProjectID  string `json:"project_id"`
		ConflictID string `json:"conflict_id"`
		Decision   string `json:"decision"`
		Reason     string `json:"reason"`
		Commit     string `json:"commit"`
	}
	_ = json.Unmarshal(bodyBytes(r), &req)
	_ = req.ProjectID
	fact, err := s.mem.Decide(memory.Decision{
		ConflictID: req.ConflictID, Decision: req.Decision, Reason: req.Reason,
		Operator: operator, Commit: req.Commit,
	})
	if err != nil {
		bad(w, trace, http.StatusBadRequest, codeOf(err), err.Error(), nil)
		return
	}
	s.adminAudit(r, "conflict.decide", map[string]any{"conflict_id": req.ConflictID, "decision": req.Decision})
	ok(w, trace, fact)
}
