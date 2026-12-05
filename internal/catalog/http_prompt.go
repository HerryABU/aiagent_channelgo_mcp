package catalog

import (
	"net/http"
	"strings"
)

// listPrompts 返回全部自定义模板与可编辑变量说明；页面据此渲染左侧列表与右侧编辑器。
func (h handler) listPrompts(w http.ResponseWriter, r *http.Request) {
	items := h.Store.Templates()
	reply(w, http.StatusOK, true, "OK", "success", map[string]any{
		"items": items, "variables": Variables(), "default_body": DefaultBody(),
		"builtin_fallback": true, "global_template": h.Store.Template("global", "") != nil,
	}, newTrace())
}

// getPrompt 按 id 取模板；global / vendor:<id>。不存在时返回空模板而非报错，便于直接新建。
func (h handler) getPrompt(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	scope, vendorID := parseScopeID(id)
	tpl := h.Store.Template(scope, vendorID)
	data := map[string]any{
		"id": id, "scope": scope, "vendor_id": vendorID,
		"variables": Variables(), "default_body": DefaultBody(), "template": tpl,
	}
	if tpl == nil {
		data["template"] = map[string]any{
			"id": templateID(scope, vendorID), "scope": scope, "vendor_id": vendorID,
			"name": defaultTemplateName(scope, vendorID), "body": "", "builtin": true,
		}
		data["saved"] = false
	} else {
		data["saved"] = true
	}
	reply(w, http.StatusOK, true, "OK", "success", data, newTrace())
}

// savePrompt 保存模板：同一 scope 覆盖式保存，保存后该厂商的接入提示词即按模板渲染。
func (h handler) savePrompt(w http.ResponseWriter, r *http.Request) {
	trace := newTrace()
	if !h.CanWrite(r) {
		reply(w, http.StatusForbidden, false, "ROLE_FORBIDDEN", "当前角色无权修改提示词", nil, trace)
		return
	}
	var req struct {
		Scope    string `json:"scope"`
		VendorID string `json:"vendor_id"`
		Name     string `json:"name"`
		Body     string `json:"body"`
		Confirm  bool   `json:"confirm"`
	}
	if err := decode(r, &req); err != nil {
		reply(w, http.StatusBadRequest, false, "TEMPLATE_BODY_INVALID", "请求体不是合法 JSON", nil, trace)
		return
	}
	if !req.Confirm {
		reply(w, http.StatusBadRequest, false, "CONFIRM_REQUIRED", "写操作需要 confirm: true", nil, trace)
		return
	}
	tpl, err := h.Store.SaveTemplate(Template{Scope: req.Scope, VendorID: req.VendorID, Name: req.Name, Body: req.Body})
	if err != nil {
		fail(w, trace, err)
		return
	}
	reply(w, http.StatusOK, true, "OK", "已保存", map[string]any{"template": tpl}, trace)
}

// resetPrompt 删除自定义模板，回退到内置完整提示词或全局模板。
func (h handler) resetPrompt(w http.ResponseWriter, r *http.Request) {
	trace := newTrace()
	if !h.CanWrite(r) {
		reply(w, http.StatusForbidden, false, "ROLE_FORBIDDEN", "当前角色无权重置提示词", nil, trace)
		return
	}
	var req struct {
		ID      string `json:"id"`
		Confirm bool   `json:"confirm"`
	}
	if err := decode(r, &req); err != nil {
		reply(w, http.StatusBadRequest, false, "TEMPLATE_BODY_INVALID", "请求体不是合法 JSON", nil, trace)
		return
	}
	if !req.Confirm {
		reply(w, http.StatusBadRequest, false, "CONFIRM_REQUIRED", "写操作需要 confirm: true", nil, trace)
		return
	}
	scope, vendorID := parseScopeID(req.ID)
	if err := h.Store.DeleteTemplate(scope, vendorID); err != nil {
		fail(w, trace, err)
		return
	}
	reply(w, http.StatusOK, true, "OK", "已重置为内置提示词", map[string]any{"id": req.ID}, trace)
}

// previewPrompt 用真实 key 渲染模板，返回可直接粘贴的接入提示词。
func (h handler) previewPrompt(w http.ResponseWriter, r *http.Request) {
	trace := newTrace()
	var req struct {
		ID       string `json:"id"`
		Body     string `json:"body"`
		KeyID    string `json:"key_id"`
		VendorID string `json:"vendor_id"`
	}
	if err := decode(r, &req); err != nil {
		reply(w, http.StatusBadRequest, false, "TEMPLATE_BODY_INVALID", "请求体不是合法 JSON", nil, trace)
		return
	}
	body := strings.TrimSpace(req.Body)
	scope, tplVendor := parseScopeID(req.ID)
	// 变量用的厂商与模板归属分开：模板取全局时，也可以按某个厂商的参数预览。
	vendorForVars := normalizeID(req.VendorID)
	if vendorForVars == "" {
		vendorForVars = tplVendor
	}
	if body == "" {
		if tpl := h.Store.Template(scope, tplVendor); tpl != nil {
			body = tpl.Body
		}
	}
	if body == "" {
		reply(w, http.StatusBadRequest, false, "TEMPLATE_BODY_REQUIRED", "没有可预览的正文：请先填写模板或选择已有模板", nil, trace)
		return
	}
	vars, err := h.Vars(r, strings.TrimSpace(req.KeyID), vendorForVars)
	if err != nil {
		reply(w, http.StatusBadRequest, false, "PROMPT_VARS_FAILED", err.Error(), nil, trace)
		return
	}
	reply(w, http.StatusOK, true, "OK", "success", map[string]any{
		"prompt": Render(body, vars), "vars": vars, "vendor_id": vendorForVars,
	}, trace)
}

// parseScopeID 把对外的 global / vendor:<id> 解析成存储用的 scope 与厂商 ID。
func parseScopeID(id string) (string, string) {
	id = strings.TrimSpace(id)
	if strings.HasPrefix(id, "vendor:") {
		return "vendor", strings.TrimPrefix(id, "vendor:")
	}
	return "global", ""
}
