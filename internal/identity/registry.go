package identity

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// KeyRecord 是 key 的签发记录；身份三元组在签发时绑定，不可由总线代填。
type KeyRecord struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	SecretHash    string   `json:"secret_hash"`
	LastFour      string   `json:"last_four"`
	VendorID      string   `json:"vendor_id"`
	AgentName     string   `json:"agent_name"`
	Domain        string   `json:"domain"`
	Projects      []string `json:"projects"`
	Channels      []string `json:"channels"`
	MaxConcurrent int      `json:"max_concurrent"`
	RatePerSec    int      `json:"rate_per_sec"`
	Status        string   `json:"status"`
	CreatedAt     string   `json:"created_at"`
	RevokedAt     string   `json:"revoked_at,omitempty"`
}

// IssueRequest 是管理端签发 key 的输入。
type IssueRequest struct {
	Name          string   `json:"name"`
	VendorID      string   `json:"vendor_id"`
	AgentName     string   `json:"agent_name"`
	Domain        string   `json:"domain"`
	Projects      []string `json:"projects"`
	Channels      []string `json:"channels"`
	MaxConcurrent int      `json:"max_concurrent"`
	RatePerSec    int      `json:"rate_per_sec"`
}

// Registry 管理 key 的签发记录，仅持久化摘要。
type Registry struct {
	mu     sync.RWMutex
	path   string
	keys   map[string]*KeyRecord
	byHash map[string]string
}

// BootstrapSecret 是本地引导用 key，仅用于首次启动与自检，应尽快轮换。
const BootstrapSecret = "channelgo-bootstrap-local-key"

// BootstrapRecord 返回与 BootstrapSecret 绑定的引导身份记录。
func BootstrapRecord() KeyRecord {
	return KeyRecord{
		ID: "BOOTSTRAP-LOCAL", Name: "bootstrap", SecretHash: Hash(BootstrapSecret),
		LastFour: LastFour(BootstrapSecret), VendorID: "workbuddy", AgentName: "WorkBuddy",
		Domain: "default", Projects: []string{"default"},
		Channels:      []string{"broadcast", "direct", "topic"},
		MaxConcurrent: 8, RatePerSec: 100, Status: "active", CreatedAt: now(),
	}
}

// NewRegistry 从 path 载入签发记录；文件不存在时写入引导记录。
func NewRegistry(path string) (*Registry, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	r := &Registry{path: path, keys: map[string]*KeyRecord{}, byHash: map[string]string{}}
	b, err := os.ReadFile(path)
	if err == nil {
		var list []KeyRecord
		if err := json.Unmarshal(b, &list); err != nil {
			return nil, err
		}
		for i := range list {
			r.keys[list[i].ID] = &list[i]
			r.byHash[list[i].SecretHash] = list[i].ID
		}
		return r, nil
	}
	if !os.IsNotExist(err) {
		return nil, err
	}
	boot := BootstrapRecord()
	r.keys[boot.ID] = &boot
	r.byHash[boot.SecretHash] = boot.ID
	return r, r.persistLocked()
}

// Issue 签发新 key，明文仅通过返回值展示一次。
func (r *Registry) Issue(req IssueRequest) (string, *KeyRecord, error) {
	if req.VendorID == "" || req.AgentName == "" || len(req.Projects) == 0 {
		return "", nil, fail("KEY_ISSUE_INVALID", "厂商、agent 名与项目集合必填")
	}
	secret, err := randomSecret()
	if err != nil {
		return "", nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	id := "K-" + secret[:8]
	rec := KeyRecord{
		ID: id, Name: req.Name, SecretHash: Hash(secret), LastFour: LastFour(secret),
		VendorID: req.VendorID, AgentName: req.AgentName, Domain: req.Domain,
		Projects: req.Projects, Channels: req.Channels,
		MaxConcurrent: req.MaxConcurrent, RatePerSec: req.RatePerSec,
		Status: "active", CreatedAt: now(),
	}
	r.keys[id] = &rec
	r.byHash[rec.SecretHash] = id
	return secret, &rec, r.persistLocked()
}

func randomSecret() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "cgk_" + hex.EncodeToString(b), nil
}

// Verify 校验 Bearer key 状态，返回其签发记录副本。
func (r *Registry) Verify(secret string) (*KeyRecord, error) {
	if secret == "" {
		return nil, fail("KEY_MISSING", "缺少 Authorization: Bearer <access_key>")
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	id, ok := r.byHash[Hash(secret)]
	if !ok {
		return nil, fail("KEY_INVALID", "key 与签发记录不匹配")
	}
	rec := r.keys[id]
	switch rec.Status {
	case "active":
		cp := *rec
		return &cp, nil
	case "frozen":
		return nil, fail("KEY_FROZEN", "key 已被冻结")
	default:
		return nil, fail("KEY_REVOKED", "key 已被吊销")
	}
}

// Authenticate 校验 key 与身份三元组的一致性（FR-A8 / CP-20）。
func (r *Registry) Authenticate(h http.Header) (*KeyRecord, error) {
	rec, err := r.Verify(Bearer(h))
	if err != nil {
		return nil, err
	}
	t, missing := FromHeaders(h)
	if len(missing) > 0 {
		return nil, fail("IDENTITY_MISSING", "缺少身份请求头: "+join(missing, ","))
	}
	if t.VendorID != rec.VendorID || t.AgentName != rec.AgentName || t.KeyID != rec.ID {
		return nil, fail("IDENTITY_MISMATCH", "身份三元组与 key 签发记录不一致")
	}
	return rec, nil
}

// SetStatus 冻结、恢复或吊销指定 key。
func (r *Registry) SetStatus(id, status string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok := r.keys[id]
	if !ok {
		return fail("KEY_NOT_FOUND", "key 不存在")
	}
	if status != "active" && status != "frozen" && status != "revoked" {
		return fail("KEY_STATUS_INVALID", "状态必须是 active/frozen/revoked")
	}
	rec.Status = status
	if status == "revoked" {
		rec.RevokedAt = now()
	}
	return r.persistLocked()
}

// Rotate 轮换 key，返回新明文并作废旧明文。
func (r *Registry) Rotate(id string) (string, error) {
	secret, err := randomSecret()
	if err != nil {
		return "", err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok := r.keys[id]
	if !ok {
		return "", fail("KEY_NOT_FOUND", "key 不存在")
	}
	delete(r.byHash, rec.SecretHash)
	rec.SecretHash = Hash(secret)
	rec.LastFour = LastFour(secret)
	rec.CreatedAt = now()
	r.byHash[rec.SecretHash] = id
	return secret, r.persistLocked()
}

// List 返回按 ID 排序的签发记录快照，不含可用明文。
func (r *Registry) List() []KeyRecord {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]KeyRecord, 0, len(r.keys))
	for _, rec := range r.keys {
		out = append(out, *rec)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (r *Registry) persistLocked() error {
	list := make([]KeyRecord, 0, len(r.keys))
	for _, rec := range r.keys {
		list = append(list, *rec)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(r.path, b, 0o600)
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }
func join(parts []string, sep string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += sep
		}
		out += p
	}
	return out
}
