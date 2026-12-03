// Package memory 只处理 .pubcodex 的分片记忆读写、版本与冲突，不处理消息传输。
package memory

// Visibility 描述条目可见范围。
type Visibility struct {
	Domains []string `json:"domains"`
	KeyIDs  []string `json:"key_ids,omitempty"`
}

// Fact 是一条已确认共识；History 保存历史版本。
type Fact struct {
	ID         string     `json:"id"`
	Version    int        `json:"version"`
	VendorID   string     `json:"vendor_id"`
	AgentName  string     `json:"agent_name"`
	WrittenAt  string     `json:"written_at"`
	Commit     string     `json:"commit"`
	Visibility Visibility `json:"visibility"`
	Status     string     `json:"status"`
	Content    string     `json:"content"`
	History    []Fact     `json:"history,omitempty"`
}

// EntryFile 是一个分片文件；每个文件只承载一类事实。
type EntryFile struct {
	ProjectID string `json:"project_id"`
	File      string `json:"file"`
	Facts     []Fact `json:"facts"`
}

// WriteRequest 是写入请求；ExpectedVersion 实现乐观锁。
type WriteRequest struct {
	ProjectID       string
	File            string
	FactID          string
	Content         string
	ExpectedVersion int
	VendorID        string
	AgentName       string
	Commit          string
	Visibility      Visibility
}

// Conflict 记录同事实的并发写入冲突。
type Conflict struct {
	ID         string `json:"id"`
	ProjectID  string `json:"project_id"`
	File       string `json:"file"`
	FactID     string `json:"fact_id"`
	Current    Fact   `json:"current"`
	Incoming   Fact   `json:"incoming"`
	DetectedAt string `json:"detected_at"`
	Status     string `json:"status"`
	Decision   string `json:"decision,omitempty"`
	Reason     string `json:"reason,omitempty"`
	Operator   string `json:"operator,omitempty"`
	Commit     string `json:"commit,omitempty"`
}

// Index 声明允许的分片文件，防止随意新建平行目录。
type Index struct {
	Version         string   `json:"version"`
	AllowedFiles    []string `json:"allowed_files"`
	AllowedDirs     []string `json:"allowed_dirs"`
	MaxFactsPerFile int      `json:"max_facts_per_file"`
}

// Error 携带公共记忆的对外错误码。
type Error struct {
	Code, Message string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

func fail(code, msg string) error { return &Error{Code: code, Message: msg} }
