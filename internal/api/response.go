package api

import (
	"aiagent_channelgo_mcp/internal/identity"
	"aiagent_channelgo_mcp/internal/memory"
	"aiagent_channelgo_mcp/internal/message"
	"aiagent_channelgo_mcp/internal/project"
	"encoding/json"
	"net/http"
)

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
		"CHANGE_ACTION_INVALID", "MAJOR_CHANGE_CONFIRM_REQUIRED", "CONFIRM_REQUIRED":
		return http.StatusBadRequest
	case "KEY_FROZEN", "KEY_REVOKED", "PROJECT_INVALID", "MEMORY_CONFLICT", "MEMORY_FROZEN":
		return http.StatusForbidden
	case "KEY_NOT_FOUND", "CONFLICT_NOT_FOUND", "MEMORY_FACT_NOT_FOUND", "PROJECT_NOT_FOUND":
		return http.StatusNotFound
	}
	return http.StatusInternalServerError
}
