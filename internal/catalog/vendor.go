package catalog

import (
	"sort"
	"strings"
	"time"
)

// Vendor 是 Agent 厂商（运行环境/提供方）登记项：WorkBuddy、Codex、Cursor 等。
// ID 用作 key 的 vendor_id 与提示词模板的归属，创建后不可改。
type Vendor struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Kind      string   `json:"kind"`
	Homepage  string   `json:"homepage"`
	Agents    []string `json:"agents"`
	Notes     string   `json:"notes"`
	Enabled   bool     `json:"enabled"`
	Builtin   bool     `json:"builtin"`
	CreatedAt string   `json:"created_at"`
	UpdatedAt string   `json:"updated_at"`
}

// Kinds 是厂商类型枚举：本地 CLI、编辑器插件、云端 API、其它。
var Kinds = []string{"cli", "ide", "api", "other"}

// presets 是内置厂商；升级后新增的条目会在载入时补进已有登记表，但不覆盖用户改动。
func presets() []Vendor {
	now := time.Now().Format(time.RFC3339)
	return []Vendor{
		{ID: "workbuddy", Name: "WorkBuddy", Kind: "ide", Homepage: "https://www.workbuddy.cn",
			Agents: []string{"WorkBuddy"}, Notes: "桌面智能体，内置浏览器与本地文件能力。", Enabled: true, Builtin: true, CreatedAt: now, UpdatedAt: now},
		{ID: "codex", Name: "Codex CLI", Kind: "cli", Homepage: "https://github.com/openai/codex",
			Agents: []string{"codex"}, Notes: "OpenAI 官方命令行 Agent。", Enabled: true, Builtin: true, CreatedAt: now, UpdatedAt: now},
		{ID: "coder", Name: "Coder", Kind: "cli", Homepage: "https://coder.com",
			Agents: []string{"coder"}, Notes: "自托管开发环境与 Agent 工作区。", Enabled: true, Builtin: true, CreatedAt: now, UpdatedAt: now},
		{ID: "claude-code", Name: "Claude Code", Kind: "cli", Homepage: "https://www.anthropic.com/claude-code",
			Agents: []string{"claude"}, Notes: "Anthropic 官方命令行 Agent。", Enabled: true, Builtin: true, CreatedAt: now, UpdatedAt: now},
		{ID: "cursor", Name: "Cursor", Kind: "ide", Homepage: "https://cursor.com",
			Agents: []string{"cursor"}, Notes: "AI 代码编辑器。", Enabled: true, Builtin: true, CreatedAt: now, UpdatedAt: now},
	}
}

// VendorView 是列表展示用的厂商视图，附带 key 与模板计数。
type VendorView struct {
	Vendor
	KeyCount      int      `json:"keys"`
	AgentNames    []string `json:"agent_names"`
	TemplateID    string   `json:"template_id"`
	TemplateName  string   `json:"template_name"`
	TemplateSaved bool     `json:"template_saved"`
}

// Vendors 返回按内置优先、ID 升序排列的厂商列表。
func (s *Store) Vendors() []Vendor {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := append([]Vendor(nil), s.data.Vendors...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Builtin != out[j].Builtin {
			return out[i].Builtin
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// Vendor 按 ID 精确查找；空 ID 返回 nil。
func (s *Store) Vendor(id string) *Vendor {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for i := range s.data.Vendors {
		if s.data.Vendors[i].ID == id {
			v := s.data.Vendors[i]
			return &v
		}
	}
	return nil
}

// SaveVendor 新增或更新厂商：ID 不可变、名称必填、类型须在枚举内。
func (s *Store) SaveVendor(v Vendor) (*Vendor, error) {
	v.ID = normalizeID(v.ID)
	if !validID(v.ID) {
		return nil, &Error{Code: "VENDOR_ID_INVALID", Message: "厂商 ID 只能是小写字母、数字、点、下划线或短横线，长度 2-32"}
	}
	v.Name = strings.TrimSpace(v.Name)
	if v.Name == "" {
		return nil, &Error{Code: "VENDOR_NAME_REQUIRED", Message: "厂商名称必填"}
	}
	v.Kind = pickKind(v.Kind)
	v.Homepage = strings.TrimSpace(v.Homepage)
	v.Agents = cleanList(v.Agents)
	v.Notes = strings.TrimSpace(v.Notes)
	now := time.Now().Format(time.RFC3339)

	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Vendors {
		if s.data.Vendors[i].ID != v.ID {
			continue
		}
		v.Builtin = s.data.Vendors[i].Builtin
		v.CreatedAt = s.data.Vendors[i].CreatedAt
		v.UpdatedAt = now
		s.data.Vendors[i] = v
		if err := s.persistLocked(); err != nil {
			return nil, err
		}
		return &v, nil
	}
	v.Builtin = false
	v.CreatedAt = now
	v.UpdatedAt = now
	s.data.Vendors = append(s.data.Vendors, v)
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return &v, nil
}

// DeleteVendor 删除自建厂商；内置厂商只能停用，避免误删预置身份。
func (s *Store) DeleteVendor(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Vendors {
		if s.data.Vendors[i].ID != id {
			continue
		}
		if s.data.Vendors[i].Builtin {
			return &Error{Code: "VENDOR_BUILTIN_LOCKED", Message: "内置厂商不可删除，可改为停用"}
		}
		s.data.Vendors = append(s.data.Vendors[:i], s.data.Vendors[i+1:]...)
		kept := s.data.Templates[:0]
		for _, t := range s.data.Templates {
			if t.VendorID != id {
				kept = append(kept, t)
			}
		}
		s.data.Templates = kept
		return s.persistLocked()
	}
	return &Error{Code: "VENDOR_NOT_FOUND", Message: "厂商不存在"}
}

// normalizeID 统一小写并去掉首尾空白。
func normalizeID(id string) string { return strings.ToLower(strings.TrimSpace(id)) }

// validID 校验厂商 ID 的字符与长度。
func validID(id string) bool {
	if len(id) < 2 || len(id) > 32 {
		return false
	}
	for _, c := range id {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.' {
			continue
		}
		return false
	}
	return true
}

// pickKind 把未知类型收敛到 other，保证前端下拉与存储一致。
func pickKind(kind string) string {
	for _, k := range Kinds {
		if k == kind {
			return kind
		}
	}
	return "other"
}

// cleanList 去空白、去空项并保持顺序去重。
func cleanList(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, item := range in {
		item = strings.TrimSpace(item)
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	return out
}
