package catalog

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

// Options 是注册 HTTP 路由所需的依赖；鉴权与提示词变量由 api 层注入，catalog 不反向依赖 api。
type Options struct {
	Store *Store
	// KeyCount 返回某厂商名下有效 key 数量，用于列表展示。
	KeyCount func(vendorID string) int
	// AgentNames 汇总某厂商实际接入过的 Agent 名（来自 key 记录）。
	AgentNames func(vendorID string) []string
	// CanWrite 判定当前请求是否有管理写权限（admin/ops）。
	CanWrite func(*http.Request) bool
	// Vars 用某个 key 生成模板变量表；keyID 为空时用厂商默认参数。
	Vars func(r *http.Request, keyID, vendorID string) (map[string]string, error)
	// Wrap 由 api 层注入管理端鉴权中间件；catalog 不自带鉴权，避免绕过角色校验。
	Wrap func(http.HandlerFunc) http.HandlerFunc
}

type handler struct{ Options }

// Register 把厂商与提示词相关路由挂到 mux 上；每条路由都经 Wrap 做管理端鉴权。
func Register(mux *http.ServeMux, o Options) {
	h := handler{o}
	wrap := o.Wrap
	if wrap == nil {
		wrap = func(next http.HandlerFunc) http.HandlerFunc { return next }
	}
	mux.HandleFunc("GET /v1/admin/vendors", wrap(h.listVendors))
	mux.HandleFunc("POST /v1/admin/vendor/save", wrap(h.saveVendor))
	mux.HandleFunc("POST /v1/admin/vendor/delete", wrap(h.deleteVendor))
	mux.HandleFunc("GET /v1/admin/prompts", wrap(h.listPrompts))
	mux.HandleFunc("GET /v1/admin/prompt", wrap(h.getPrompt))
	mux.HandleFunc("POST /v1/admin/prompt/save", wrap(h.savePrompt))
	mux.HandleFunc("POST /v1/admin/prompt/reset", wrap(h.resetPrompt))
	mux.HandleFunc("POST /v1/admin/prompt/preview", wrap(h.previewPrompt))
	mux.HandleFunc("GET /v1/admin/system-prompt", wrap(h.getSystemPrompt))
	mux.HandleFunc("POST /v1/admin/system-prompt/save", wrap(h.saveSystemPrompt))
	mux.HandleFunc("POST /v1/admin/system-prompt/reset", wrap(h.resetSystemPrompt))
}

// listVendors 返回厂商列表，附带 key 数、实际 Agent 名与模板状态。
func (h handler) listVendors(w http.ResponseWriter, r *http.Request) {
	items := make([]VendorView, 0)
	for _, v := range h.Store.Vendors() {
		view := VendorView{Vendor: v, KeyCount: h.KeyCount(v.ID), AgentNames: h.AgentNames(v.ID)}
		if t := h.Store.Template("vendor", v.ID); t != nil {
			view.TemplateID, view.TemplateName, view.TemplateSaved = t.ID, t.Name, true
		} else if t := h.Store.Template("global", ""); t != nil {
			view.TemplateID, view.TemplateName = t.ID, t.Name+"（全局）"
		}
		items = append(items, view)
	}
	reply(w, http.StatusOK, true, "OK", "success", map[string]any{
		"items": items, "kinds": Kinds, "global_template": h.Store.Template("global", "") != nil,
	}, newTrace())
}

// saveVendor 新增或更新厂商；写操作需管理权限与 confirm。
func (h handler) saveVendor(w http.ResponseWriter, r *http.Request) {
	trace := newTrace()
	if !h.CanWrite(r) {
		reply(w, http.StatusForbidden, false, "ROLE_FORBIDDEN", "当前角色无权修改厂商", nil, trace)
		return
	}
	var req struct {
		Vendor
		Confirm bool `json:"confirm"`
	}
	if err := decode(r, &req); err != nil {
		reply(w, http.StatusBadRequest, false, "VENDOR_BODY_INVALID", "请求体不是合法 JSON", nil, trace)
		return
	}
	if !req.Confirm {
		reply(w, http.StatusBadRequest, false, "CONFIRM_REQUIRED", "写操作需要 confirm: true", nil, trace)
		return
	}
	v, err := h.Store.SaveVendor(req.Vendor)
	if err != nil {
		fail(w, trace, err)
		return
	}
	reply(w, http.StatusOK, true, "OK", "已保存", map[string]any{"vendor": v}, trace)
}

// deleteVendor 删除自建厂商；内置厂商返回 VENDOR_BUILTIN_LOCKED。
func (h handler) deleteVendor(w http.ResponseWriter, r *http.Request) {
	trace := newTrace()
	if !h.CanWrite(r) {
		reply(w, http.StatusForbidden, false, "ROLE_FORBIDDEN", "当前角色无权删除厂商", nil, trace)
		return
	}
	var req struct {
		ID      string `json:"id"`
		Confirm bool   `json:"confirm"`
	}
	if err := decode(r, &req); err != nil {
		reply(w, http.StatusBadRequest, false, "VENDOR_BODY_INVALID", "请求体不是合法 JSON", nil, trace)
		return
	}
	if !req.Confirm {
		reply(w, http.StatusBadRequest, false, "CONFIRM_REQUIRED", "写操作需要 confirm: true", nil, trace)
		return
	}
	if err := h.Store.DeleteVendor(normalizeID(req.ID)); err != nil {
		fail(w, trace, err)
		return
	}
	reply(w, http.StatusOK, true, "OK", "已删除", map[string]any{"id": normalizeID(req.ID)}, trace)
}

// decode 限制请求体大小并解码 JSON。
func decode(r *http.Request, out any) error {
	b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

// fail 把 catalog 错误映射成合适的 HTTP 状态与错误码。
func fail(w http.ResponseWriter, trace string, err error) {
	if e, ok := err.(*Error); ok {
		status := http.StatusBadRequest
		if e.Code == "VENDOR_NOT_FOUND" || e.Code == "TEMPLATE_NOT_FOUND" {
			status = http.StatusNotFound
		}
		reply(w, status, false, e.Code, e.Message, nil, trace)
		return
	}
	reply(w, http.StatusInternalServerError, false, "CATALOG_STORE_FAILED", err.Error(), nil, trace)
}

// reply 输出与总线一致的统一响应结构（ok/code/message/data/trace_id）。
func reply(w http.ResponseWriter, status int, ok bool, code, msg string, data any, trace string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok": ok, "code": code, "message": msg, "data": data, "trace_id": trace,
	})
}

// newTrace 生成 12 位十六进制追踪号；与 api 层格式保持可读一致。
func newTrace() string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return strings.Repeat("0", 12)
	}
	return hex.EncodeToString(b)
}
