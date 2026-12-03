// Package audit 只负责审计与违规流的落盘、查询与聚合，不做业务判定。
package audit

import "aiagent_channelgo_mcp/internal/identity"

// Record 是一条审计记录；任何记录都必须能反查到身份三元组。
type Record struct {
	ID        string          `json:"id"`
	ProjectID string          `json:"project_id"`
	At        string          `json:"at"`
	Action    string          `json:"action"`
	Actor     identity.Triple `json:"actor"`
	SourceIP  string          `json:"source_ip,omitempty"`
	TraceID   string          `json:"trace_id,omitempty"`
	Detail    map[string]any  `json:"detail,omitempty"`
}

// Violation 是独立违规流中的一条记录。
type Violation struct {
	Record
	Kind string `json:"kind"`
	Code string `json:"code"`
}

// Filter 是审计查询条件。
type Filter struct {
	ProjectID, Actor, KeyID, Action, Since, Until string
	Limit                                         int
}
