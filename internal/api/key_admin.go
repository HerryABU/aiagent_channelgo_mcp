package api

import (
	"aiagent_channelgo_mcp/internal/catalog"
	"aiagent_channelgo_mcp/internal/identity"
	"aiagent_channelgo_mcp/internal/prompt"
	"encoding/json"
	"net/http"
)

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
			"domain": k.Domain, "projects": k.Projects, "rooms": k.Rooms, "status": k.Status,
			"masked": "****" + k.LastFour, "connected": registered[k.AgentName] && k.Status == "active",
			"rate_per_sec": k.RatePerSec, "max_concurrent": k.MaxConcurrent, "created_at": k.CreatedAt,
		})
	}
	ok(w, trace, map[string]any{"items": out})
}

func (s *Server) issueKey(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	if !requireRole(w, r, "admin", "ops") || !requireConfirmWrite(w, r) {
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
		bad(w, trace, statusOf(codeOf(err)), codeOf(err), err.Error(), nil)
		return
	}
	s.adminAudit(r, "key.issue", map[string]any{"key_id": rec.ID, "rooms": rec.Rooms, "custom_secret": req.Secret != ""})
	text, tpl := s.renderPrompt(s.promptInput(*rec, secret, baseURL(r)))
	ok(w, trace, map[string]any{
		"key_id": rec.ID, "secret": secret, "record": rec,
		"prompt": text, "template": tpl,
		"warning": "明文仅展示一次；提示词已包含明文，请立即复制保存",
	})
}

func (s *Server) changeKeyStatus(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	if !requireRole(w, r, "admin", "ops") || !requireConfirmWrite(w, r) {
		return
	}
	var req struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	_ = json.Unmarshal(bodyBytes(r), &req)
	if err := s.keys.SetStatus(req.ID, req.Status); err != nil {
		bad(w, trace, statusOf(codeOf(err)), codeOf(err), err.Error(), nil)
		return
	}
	if req.Status != "active" {
		if rec := s.keys.Get(req.ID); rec != nil {
			s.bus.Unregister(rec.AgentName)
		}
	}
	s.adminAudit(r, "key.status", map[string]any{"key_id": req.ID, "status": req.Status})
	ok(w, trace, map[string]any{"key_id": req.ID, "status": req.Status})
}

func (s *Server) rotateKey(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	if !requireRole(w, r, "admin", "ops") || !requireConfirmWrite(w, r) {
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(bodyBytes(r), &req)
	secret, err := s.keys.Rotate(req.ID)
	if err != nil {
		bad(w, trace, statusOf(codeOf(err)), codeOf(err), err.Error(), nil)
		return
	}
	rec := s.keys.Get(req.ID)
	s.adminAudit(r, "key.rotate", map[string]any{"key_id": req.ID})
	data := map[string]any{"key_id": req.ID, "secret": secret, "warning": "明文仅展示一次"}
	if rec != nil {
		text, tpl := s.renderPrompt(s.promptInput(*rec, secret, baseURL(r)))
		data["record"] = rec
		data["prompt"] = text
		data["template"] = tpl
	}
	ok(w, trace, data)
}

// updateKey 允许管理员手动修改 key 的归属、项目、房间、限流规则与明文。
func (s *Server) updateKey(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	if !requireRole(w, r, "admin", "ops") || !requireConfirmWrite(w, r) {
		return
	}
	var req struct {
		ID string `json:"id"`
		identity.UpdateRequest
	}
	_ = json.Unmarshal(bodyBytes(r), &req)
	before := s.keys.Get(req.ID)
	rec, secret, err := s.keys.Update(req.ID, req.UpdateRequest)
	if err != nil {
		bad(w, trace, statusOf(codeOf(err)), codeOf(err), err.Error(), nil)
		return
	}
	if before != nil && before.AgentName != rec.AgentName {
		s.bus.Unregister(before.AgentName)
	}
	s.adminAudit(r, "key.update", map[string]any{
		"key_id": rec.ID, "agent_name": rec.AgentName, "rooms": rec.Rooms,
		"rate_per_sec": rec.RatePerSec, "max_concurrent": rec.MaxConcurrent, "secret_rotated": secret != "",
	})
	text, tpl := s.renderPrompt(s.promptInput(*rec, secret, baseURL(r)))
	data := map[string]any{
		"record": rec, "secret": secret, "secret_rotated": secret != "",
		"prompt": text, "template": tpl,
	}
	if secret == "" {
		data["warning"] = "未提供新明文；提示词中的 key 为占位符，可再次粘贴明文生成"
	}
	ok(w, trace, data)
}

// keyPrompt 生成可复制的 Agent 接入提示词；未提供明文时使用占位符。
func (s *Server) keyPrompt(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	if !requireRole(w, r, "admin", "ops") {
		return
	}
	var req struct {
		ID     string `json:"id"`
		Secret string `json:"secret"`
	}
	_ = json.Unmarshal(bodyBytes(r), &req)
	rec := s.keys.Get(req.ID)
	if rec == nil {
		bad(w, trace, http.StatusNotFound, "KEY_NOT_FOUND", "key 不存在", nil)
		return
	}
	secret := req.Secret
	if secret != "" && identity.Hash(secret) != rec.SecretHash {
		bad(w, trace, http.StatusBadRequest, "KEY_SECRET_MISMATCH", "提供的明文与该 key 记录不匹配", nil)
		return
	}
	text, tpl := s.renderPrompt(s.promptInput(*rec, secret, baseURL(r)))
	ok(w, trace, map[string]any{
		"prompt":       text,
		"key_included": secret != "",
		"template":     tpl,
	})
}

// renderPrompt 优先生效可编辑模板；没有任何模板时退回内置完整提示词。
// 第二个返回值是实际使用的模板 ID，"builtin" 表示内置提示词。
func (s *Server) renderPrompt(in prompt.Input) (string, string) {
	if tpl := s.cat.Effective(in.VendorID); tpl != nil {
		return catalog.Render(tpl.Body, prompt.Vars(in)), tpl.ID
	}
	return prompt.Build(in), "builtin"
}

// vendorKeyCount 统计某厂商名下有效 key 数量。
func (s *Server) vendorKeyCount(vendorID string) int {
	count := 0
	for _, rec := range s.keys.List() {
		if rec.VendorID == vendorID && rec.Status == "active" {
			count++
		}
	}
	return count
}

// vendorAgentNames 汇总某厂商实际签发过的 Agent 名，去重后按首次出现排序。
func (s *Server) vendorAgentNames(vendorID string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, rec := range s.keys.List() {
		if rec.VendorID != vendorID || rec.AgentName == "" || seen[rec.AgentName] {
			continue
		}
		seen[rec.AgentName] = true
		out = append(out, rec.AgentName)
	}
	return out
}

// promptVars 为模板预览构造变量表：给了 key 就用该 key 的真实身份，否则用厂商默认参数。
func (s *Server) promptVars(r *http.Request, keyID, vendorID string) (map[string]string, error) {
	if keyID != "" {
		rec := s.keys.Get(keyID)
		if rec == nil {
			return nil, &identity.Error{Code: "KEY_NOT_FOUND", Message: "预览用的 key 不存在"}
		}
		return prompt.Vars(s.promptInput(*rec, "", baseURL(r))), nil
	}
	projects := s.projectReg.List()
	primary := prompt.Project{Name: "default", Folder: "default"}
	if len(projects) > 0 {
		primary = prompt.Project{Name: projects[0].Name, Folder: projects[0].Folder, Aliases: projects[0].Aliases}
	}
	rooms := []prompt.Room{{ID: "main", Name: "主控室"}}
	for _, found := range s.rooms.List(primary.Folder) {
		if found.ArchivedAt == "" {
			rooms = []prompt.Room{{ID: found.ID, Name: found.Name}}
			break
		}
	}
	agent := "agent"
	if v := s.cat.Vendor(vendorID); v != nil && len(v.Agents) > 0 {
		agent = v.Agents[0]
	}
	return prompt.Vars(prompt.Input{
		BaseURL: baseURL(r), KeyID: "PREVIEW", VendorID: vendorID, AgentName: agent, Domain: "default",
		Projects: []prompt.Project{primary}, Rooms: rooms, RatePerSec: 10, MaxConcurrent: 4,
	}), nil
}

// promptInput 汇总项目与房间的可读标识，供提示词生成复用。
func (s *Server) promptInput(rec identity.KeyRecord, secret, base string) prompt.Input {
	projects := make([]prompt.Project, 0, len(rec.Projects))
	for _, folder := range rec.Projects {
		ref := prompt.Project{Name: folder, Folder: folder}
		for _, p := range s.projectReg.List() {
			if p.Folder == folder {
				ref = prompt.Project{Name: p.Name, Folder: p.Folder, Aliases: p.Aliases}
				break
			}
		}
		projects = append(projects, ref)
	}
	primary := ""
	if len(rec.Projects) > 0 {
		primary = rec.Projects[0]
	}
	rooms := make([]prompt.Room, 0, len(rec.Rooms))
	for _, id := range rec.Rooms {
		name := id
		if found := s.rooms.Get(primary, id); found != nil {
			name = found.Name
		}
		rooms = append(rooms, prompt.Room{ID: id, Name: name})
	}
	if len(rooms) == 0 {
		for _, found := range s.rooms.List(primary) {
			if found.ArchivedAt == "" {
				rooms = append(rooms, prompt.Room{ID: found.ID, Name: found.Name})
			}
		}
	}
	if len(rooms) == 0 {
		rooms = append(rooms, prompt.Room{ID: "main", Name: "主控室"})
	}
	return prompt.Input{
		BaseURL: base, Key: secret, KeyID: rec.ID, VendorID: rec.VendorID, AgentName: rec.AgentName,
		Domain: rec.Domain, Projects: projects, Rooms: rooms,
		RatePerSec: rec.RatePerSec, MaxConcurrent: rec.MaxConcurrent,
	}
}

func baseURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}
