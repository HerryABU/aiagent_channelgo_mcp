package message

import (
	"aiagent_channelgo_mcp/internal/identity"
	"time"
)

// Delivery 描述投递模式与显式范围；广播无范围为非法。
type Delivery struct {
	Mode   string `json:"mode"`
	Scope  string `json:"scope"`
	Target Target `json:"target,omitempty"`
}

// Target 是点对点或主题广播的目标。
type Target struct {
	Agent  string   `json:"agent,omitempty"`
	Agents []string `json:"agents,omitempty"`
	Topic  string   `json:"topic,omitempty"`
}

// MessagePart 是发送请求中的消息信封输入。
type MessagePart struct {
	Type      string         `json:"type"`
	SessionID string         `json:"session_id"`
	Seq       int64          `json:"seq"`
	TS        string         `json:"ts"`
	Payload   map[string]any `json:"payload"`
}

// SendRequest 是 POST /v1/messages/send 的请求体。
type SendRequest struct {
	ProjectID  string      `json:"project_id"`
	Delivery   Delivery    `json:"delivery"`
	Message    MessagePart `json:"message"`
	Visibility string      `json:"visibility,omitempty"`
}

// Envelope 是推送、拉取与订阅共用的同构消息信封（FR-C14 / FR-H20）。
type Envelope struct {
	MessageID      string          `json:"message_id"`
	Cursor         int64           `json:"cursor"`
	ProjectID      string          `json:"project_id"`
	Domain         string          `json:"domain"`
	Kind           string          `json:"kind"`
	PrincipalType  string          `json:"principal_type"`
	Sender         identity.Triple `json:"sender"`
	Delivery       Delivery        `json:"delivery"`
	Type           string          `json:"type"`
	SessionID      string          `json:"session_id"`
	Seq            int64           `json:"seq"`
	TS             string          `json:"ts"`
	AcceptedAt     string          `json:"accepted_at"`
	Payload        map[string]any  `json:"payload,omitempty"`
	Visibility     string          `json:"visibility"`
	VisibleTo      []string        `json:"visible_to"`
	Status         string          `json:"status"`
	IdempotencyKey string          `json:"-"`
}

var allowedTypes = map[string]bool{
	"task_request": true, "task_reply": true, "status": true,
	"task_done": true, "task_failed": true, "action": true, "human": true,
}

// Validate 校验发送请求体；身份与项目校验由 HTTP 层先行完成。
func Validate(req *SendRequest) error {
	if req.Delivery.Mode != "broadcast" && req.Delivery.Mode != "direct" {
		return fail("DELIVERY_INVALID", "delivery.mode 必须是 broadcast 或 direct")
	}
	if req.Delivery.Scope != "domain" && req.Delivery.Scope != "topic" && req.Delivery.Scope != "agents" {
		return fail("BROADCAST_SCOPE_REQUIRED", "delivery.scope 必须为 domain/topic/agents")
	}
	if req.Delivery.Mode == "direct" && req.Delivery.Target.Agent == "" && len(req.Delivery.Target.Agents) == 0 {
		return fail("DELIVERY_INVALID", "direct 必须提供 target.agent 或 target.agents")
	}
	if req.Delivery.Scope == "topic" && req.Delivery.Target.Topic == "" {
		return fail("DELIVERY_INVALID", "scope=topic 必须提供 target.topic")
	}
	m := req.Message
	if !allowedTypes[m.Type] {
		return fail("MESSAGE_INVALID", "未知的 message.type")
	}
	if m.SessionID == "" || m.Seq <= 0 {
		return fail("MESSAGE_INVALID", "message.session_id 必填，seq 必须为正整数")
	}
	if _, err := time.Parse(time.RFC3339, m.TS); err != nil {
		return fail("MESSAGE_INVALID", "message.ts 必须是 RFC3339 时间戳")
	}
	if err := validatePayload(m.Type, m.Payload); err != nil {
		return err
	}
	if req.Visibility == "" {
		req.Visibility = "domain"
	}
	if req.Visibility != "domain" && req.Visibility != "public" && req.Visibility != "private" {
		return fail("MESSAGE_INVALID", "visibility 必须是 domain/public/private")
	}
	return nil
}

func validatePayload(typ string, p map[string]any) error {
	required := map[string][]string{
		"task_request": {"task_id", "goal", "expected_output", "handoff_context"},
		"task_reply":   {"task_id", "accept"},
		"status":       {"task_id", "state", "progress", "note"},
		"task_done":    {"task_id", "summary", "artifacts", "handoff_context"},
		"task_failed":  {"task_id", "error_code", "error_message", "retryable"},
		"action":       {"task_id", "files", "added", "deleted"},
		"human":        {"text"},
	}[typ]
	for _, key := range required {
		if _, ok := p[key]; !ok {
			return fail("MESSAGE_INVALID", "payload 缺少必填字段: "+key)
		}
	}
	if typ == "task_reply" && p["accept"] == false {
		if _, ok := p["reason"]; !ok {
			return fail("MESSAGE_INVALID", "拒绝 task_reply 必须填写 reason")
		}
	}
	return nil
}
