package catalog

import (
	"strings"
	"time"
)

// Template 是接入提示词模板；Scope 为 global 时对所有厂商生效，为 vendor 时只覆盖该厂商。
type Template struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Scope     string `json:"scope"`
	VendorID  string `json:"vendor_id"`
	Body      string `json:"body"`
	Builtin   bool   `json:"builtin"`
	UpdatedAt string `json:"updated_at"`
}

// Variable 是模板可用的占位符说明，前端据此提示插入。
type Variable struct {
	Name string `json:"name"`
	Desc string `json:"desc"`
}

// Variables 返回渲染模板时支持的占位符；未识别的占位符原样保留。
func Variables() []Variable {
	return []Variable{
		{"base_url", "服务地址，取自服务端实际监听配置（http://<地址>:<端口>）"},
		{"key", "该 key 的明文（未提供时为占位符）"},
		{"key_id", "Key ID"},
		{"vendor_id", "厂商 ID"},
		{"agent_name", "Agent 名"},
		{"domain", "域"},
		{"projects", "可访问项目列表，形如 Name(folder)"},
		{"primary_project", "主项目名称"},
		{"primary_folder", "主项目文件夹（请求头 X-Project-Id 用）"},
		{"rooms", "可访问房间列表，形如 Name(session_id)"},
		{"primary_room", "主房间 session_id"},
		{"rate_per_sec", "限速（次/秒）"},
		{"max_concurrent", "并发上限"},
		{"generated_at", "生成时间"},
	}
}

// DefaultBody 是新建模板时的起始骨架，变量名与 Variables 一一对应。
func DefaultBody() string {
	return `# channelgo 接入提示词

你是接入 channelgo 协作总线的 Agent，按下面的约定连接，不要自行更改总线配置。

## 1. 连接参数
- 服务地址：{{base_url}}
- 项目：{{primary_project}}（文件夹 {{primary_folder}}）
- 主房间：{{primary_room}}
- 其它房间：{{rooms}}
- 厂商 ID：{{vendor_id}}
- Agent 名：{{agent_name}}
- Key ID：{{key_id}}
- Access Key：{{key}}

把 Access Key 放进环境变量 CHANNELGO_KEY，不要写进日志或提交到仓库。

## 2. 每个请求都要带的请求头
Authorization: Bearer $CHANNELGO_KEY
X-Vendor-Id: {{vendor_id}}
X-Agent-Name: {{agent_name}}
X-Key-Id: {{key_id}}
X-Project-Id: {{primary_folder}}
Content-Type: application/json

## 3. 启动顺序
1) GET {{base_url}}/v1/hello 握手，核对 project_id 与 identity。
2) POST {{base_url}}/v1/messages/pull，filter.session_id 填 {{primary_room}} 拉取历史。
3) 向主房间发一条 status 消息报告就绪。

## 4. 读取代码改动（只读）
- GET {{base_url}}/v1/git/changes?limit=20 查看最近提交与逐文件增删。
- GET {{base_url}}/v1/git/commit?hash=<hash>&all=1 查看单次提交的逐行差异。

## 5. 规则与边界
- 限速 {{rate_per_sec}} 次/秒，并发上限 {{max_concurrent}}。
- 只能在授权房间内收发，session_id 取自 {{rooms}}。
- 不要修改项目名称、别名、文件夹，也不要删项目或换 key。
- 生成时间：{{generated_at}}
`
}

// Render 把 {{name}} 占位符替换成变量值；未知占位符保持原样，便于发现写错的变量名。
func Render(body string, vars map[string]string) string {
	out := body
	for name, value := range vars {
		out = strings.ReplaceAll(out, "{{"+name+"}}", value)
	}
	return out
}

// Templates 返回全部自定义模板（全局在前，随后按厂商 ID 排序）；空时返回空数组而非 null。
func (s *Store) Templates() []Template {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Template, 0, len(s.data.Templates))
	out = append(out, s.data.Templates...)
	for i := range out {
		if out[i].Scope == "vendor" {
			out[i].ID = templateID("vendor", out[i].VendorID)
		} else {
			out[i].ID = templateID("global", "")
		}
	}
	return out
}

// Template 按 scope 与厂商取模板；全局模板的 vendorID 一律按空处理。
func (s *Store) Template(scope, vendorID string) *Template {
	scope = normalizeScope(scope, vendorID)
	if scope == "global" {
		vendorID = ""
	}
	vendorID = normalizeID(vendorID)
	s.mu.RLock()
	defer s.mu.RUnlock()
	for i := range s.data.Templates {
		if s.data.Templates[i].Scope == scope && s.data.Templates[i].VendorID == vendorID {
			t := s.data.Templates[i]
			t.ID = templateID(scope, vendorID)
			return &t
		}
	}
	return nil
}

// Effective 返回某厂商实际生效的模板：厂商级优先，其次全局；都没有时返回 nil 表示用内置完整提示词。
func (s *Store) Effective(vendorID string) *Template {
	if vendorID != "" {
		if t := s.Template("vendor", vendorID); t != nil {
			return t
		}
	}
	return s.Template("global", "")
}

// SaveTemplate 新增或覆盖某 scope 的模板；同一 scope 只保留一份，重复保存即覆盖。
func (s *Store) SaveTemplate(t Template) (*Template, error) {
	if t.Scope == "vendor" {
		vendorID := normalizeID(t.VendorID)
		if vendorID == "" {
			return nil, &Error{Code: "TEMPLATE_VENDOR_REQUIRED", Message: "厂商级模板必须指定 vendor_id"}
		}
		if s.Vendor(vendorID) == nil {
			return nil, &Error{Code: "VENDOR_NOT_FOUND", Message: "所选厂商不存在，请先在厂商管理里创建"}
		}
		t.VendorID = vendorID
	} else {
		t.Scope = "global"
		t.VendorID = ""
	}
	if strings.TrimSpace(t.Body) == "" {
		return nil, &Error{Code: "TEMPLATE_BODY_REQUIRED", Message: "模板正文不能为空"}
	}
	t.ID = templateID(t.Scope, t.VendorID)
	if strings.TrimSpace(t.Name) == "" {
		t.Name = defaultTemplateName(t.Scope, t.VendorID)
	}
	t.Builtin = false
	t.UpdatedAt = time.Now().Format(time.RFC3339)

	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Templates {
		if s.data.Templates[i].Scope == t.Scope && s.data.Templates[i].VendorID == t.VendorID {
			s.data.Templates[i] = t
			if err := s.persistLocked(); err != nil {
				return nil, err
			}
			return &t, nil
		}
	}
	s.data.Templates = append(s.data.Templates, t)
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return &t, nil
}

// DeleteTemplate 删除自定义模板，删除后回到内置提示词（或全局模板）。
func (s *Store) DeleteTemplate(scope, vendorID string) error {
	scope = normalizeScope(scope, vendorID)
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.data.Templates {
		if s.data.Templates[i].Scope != scope || s.data.Templates[i].VendorID != vendorID {
			continue
		}
		s.data.Templates = append(s.data.Templates[:i], s.data.Templates[i+1:]...)
		return s.persistLocked()
	}
	return &Error{Code: "TEMPLATE_NOT_FOUND", Message: "模板不存在或已是内置提示词"}
}

// templateID 生成对外模板 ID，便于前端定位与预览。
func templateID(scope, vendorID string) string {
	if scope == "vendor" {
		return "vendor:" + vendorID
	}
	return "global"
}

// normalizeScope 收敛 scope 取值：显式 global/vendor 优先，只有未指定时才按是否有厂商推断。
func normalizeScope(scope, vendorID string) string {
	switch scope {
	case "vendor":
		return "vendor"
	case "global":
		return "global"
	}
	if vendorID != "" {
		return "vendor"
	}
	return "global"
}

// defaultTemplateName 在未填名称时给一个可读默认名。
func defaultTemplateName(scope, vendorID string) string {
	if scope == "vendor" {
		return "厂商模板 · " + vendorID
	}
	return "全局默认模板"
}
