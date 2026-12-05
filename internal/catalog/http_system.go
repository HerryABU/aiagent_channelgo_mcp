package catalog

import "net/http"

// getSystemPrompt 返回系统提示词正文、内置基线与可编辑变量；saved 表示是否已有自定义。
func (h handler) getSystemPrompt(w http.ResponseWriter, r *http.Request) {
	body, saved := h.Store.SystemPromptText()
	reply(w, http.StatusOK, true, "OK", "success", map[string]any{
		"id": "system", "name": "系统提示词（软件用法）", "body": body,
		"default_body": DefaultSystemPrompt(), "variables": Variables(), "saved": saved,
	}, newTrace())
}

// saveSystemPrompt 保存系统提示词；写操作需管理权限与 confirm。
func (h handler) saveSystemPrompt(w http.ResponseWriter, r *http.Request) {
	trace := newTrace()
	if !h.CanWrite(r) {
		reply(w, http.StatusForbidden, false, "ROLE_FORBIDDEN", "当前角色无权修改系统提示词", nil, trace)
		return
	}
	var req struct {
		Body    string `json:"body"`
		Confirm bool   `json:"confirm"`
	}
	if err := decode(r, &req); err != nil {
		reply(w, http.StatusBadRequest, false, "SYSTEM_PROMPT_INVALID", "请求体不是合法 JSON", nil, trace)
		return
	}
	if !req.Confirm {
		reply(w, http.StatusBadRequest, false, "CONFIRM_REQUIRED", "写操作需要 confirm: true", nil, trace)
		return
	}
	sp, err := h.Store.SaveSystemPrompt(req.Body)
	if err != nil {
		fail(w, trace, err)
		return
	}
	reply(w, http.StatusOK, true, "OK", "已保存，Agent 握手时即刻按此下发", map[string]any{"system_prompt": sp}, trace)
}

// resetSystemPrompt 恢复内置系统提示词。
func (h handler) resetSystemPrompt(w http.ResponseWriter, r *http.Request) {
	trace := newTrace()
	if !h.CanWrite(r) {
		reply(w, http.StatusForbidden, false, "ROLE_FORBIDDEN", "当前角色无权重置系统提示词", nil, trace)
		return
	}
	var req struct {
		Confirm bool `json:"confirm"`
	}
	if err := decode(r, &req); err != nil {
		reply(w, http.StatusBadRequest, false, "SYSTEM_PROMPT_INVALID", "请求体不是合法 JSON", nil, trace)
		return
	}
	if !req.Confirm {
		reply(w, http.StatusBadRequest, false, "CONFIRM_REQUIRED", "写操作需要 confirm: true", nil, trace)
		return
	}
	if err := h.Store.ResetSystemPrompt(); err != nil {
		fail(w, trace, err)
		return
	}
	reply(w, http.StatusOK, true, "OK", "已恢复内置系统提示词", map[string]any{"id": "system"}, trace)
}
