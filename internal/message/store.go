package message

import (
	"aiagent_channelgo_mcp/internal/project"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

type projectStore struct {
	Messages    []*Envelope       `json:"messages"`
	Idempotency map[string]string `json:"idempotency"`
	DeadLetters []*Envelope       `json:"dead_letters"`
	Cursor      int64             `json:"cursor"`
	byID        map[string]*Envelope
}

// Store 是项目隔离的消息归档；每个项目独立文件，每条记录都带 project_id。
type Store struct {
	mu       sync.RWMutex
	root     string
	projects map[string]*projectStore
}

// NewStore 载入归档目录；不存在则创建空归档。
func NewStore(root string) (*Store, error) {
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, err
	}
	s := &Store{root: root, projects: map[string]*projectStore{}}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		p := e.Name()
		b, err := os.ReadFile(filepath.Join(root, p, "messages.json"))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		var data projectStore
		if err := json.Unmarshal(b, &data); err != nil {
			return nil, err
		}
		data.byID = map[string]*Envelope{}
		for _, env := range data.Messages {
			data.byID[env.MessageID] = env
		}
		s.projects[p] = &data
	}
	return s, nil
}

// Append 归档消息；同一 Idempotency-Key 重复提交返回首次结果。
func (s *Store) Append(env *Envelope, idemKey string) (*Envelope, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.project(env.ProjectID)
	if idemKey != "" {
		if id, ok := p.Idempotency[idemKey]; ok {
			if old, ok := p.byID[id]; ok {
				return old, nil
			}
		}
	}
	p.Cursor++
	cp := *env
	cp.Cursor = p.Cursor
	cp.MessageID = newID()
	cp.AcceptedAt = time.Now().UTC().Format(time.RFC3339)
	cp.Status = "accepted"
	p.Messages = append(p.Messages, &cp)
	p.byID[cp.MessageID] = &cp
	if idemKey != "" {
		p.Idempotency[idemKey] = cp.MessageID
	}
	return &cp, s.persistLocked(env.ProjectID)
}

// Query 返回过滤后的消息与是否有更多。
func (s *Store) Query(projectID string, f Filter) ([]*Envelope, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p := s.projects[projectID]
	if p == nil {
		return nil, false
	}
	matched := make([]*Envelope, 0)
	for _, env := range p.Messages {
		if !visible(env, f) || !f.Match(env) {
			continue
		}
		matched = append(matched, env)
	}
	sort.Slice(matched, func(i, j int) bool {
		if f.Order == "asc" {
			return matched[i].Cursor < matched[j].Cursor
		}
		return matched[i].Cursor > matched[j].Cursor
	})
	limit := f.Limit
	if limit <= 0 || limit > len(matched) {
		limit = len(matched)
	}
	return matched[:limit], len(matched) > limit
}

func visible(env *Envelope, f Filter) bool {
	if env.Visibility != "private" {
		return true
	}
	if env.Sender.AgentName == f.ViewerAgent {
		return true
	}
	for _, a := range env.VisibleTo {
		if a == f.ViewerAgent {
			return true
		}
	}
	return false
}

// DeadLetter 记录投递失败的消息。
func (s *Store) DeadLetter(projectID string, env *Envelope, reason string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := *env
	cp.Status = "dead"
	cp.Payload = map[string]any{"reason": reason, "original": env.Payload}
	p := s.project(projectID)
	p.DeadLetters = append(p.DeadLetters, &cp)
	return s.persistLocked(projectID)
}

// ByID 按消息 ID 查询（用于回放）。
func (s *Store) ByID(projectID, id string) *Envelope {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p := s.projects[projectID]
	if p == nil {
		return nil
	}
	return p.byID[id]
}

// MoveProject 迁移项目归档目录；文件夹变更属于重大变更，需由 API 层先完成前置校验。
func (s *Store) MoveProject(oldID, newID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.projects[oldID]
	if p == nil {
		return nil
	}
	if s.projects[newID] != nil {
		return fmt.Errorf("目标项目归档已存在: %s", newID)
	}
	oldDir, newDir := filepath.Join(s.root, oldID), filepath.Join(s.root, newID)
	if _, err := os.Stat(newDir); err == nil {
		return fmt.Errorf("目标归档目录已存在: %s", newDir)
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(oldDir, newDir); err != nil && !os.IsNotExist(err) {
		return err
	}
	delete(s.projects, oldID)
	s.projects[newID] = p
	for _, env := range p.Messages {
		env.ProjectID = newID
	}
	for _, env := range p.DeadLetters {
		env.ProjectID = newID
	}
	return s.persistLocked(newID)
}

// SelfCheck 扫描每个项目的记录，检出缺项目维度的归档。
func (s *Store) SelfCheck() []project.CheckIssue {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var issues []project.CheckIssue
	for p, data := range s.projects {
		records := make([]map[string]any, 0, len(data.Messages))
		for _, env := range data.Messages {
			records = append(records, map[string]any{"id": env.MessageID, "project_id": env.ProjectID})
			if env.ProjectID != p {
				issues = append(issues, project.CheckIssue{Kind: "PROJECT_CROSS_CONTAMINATION", Target: env.MessageID, Detail: "归档目录与 project_id 不一致"})
			}
		}
		issues = append(issues, project.CheckRecords(records)...)
	}
	return issues
}

func (s *Store) project(id string) *projectStore {
	p := s.projects[id]
	if p == nil {
		p = &projectStore{Idempotency: map[string]string{}, byID: map[string]*Envelope{}}
		s.projects[id] = p
	}
	if p.Idempotency == nil {
		p.Idempotency = map[string]string{}
	}
	if p.byID == nil {
		p.byID = map[string]*Envelope{}
		for _, env := range p.Messages {
			p.byID[env.MessageID] = env
		}
	}
	return p
}

func (s *Store) persistLocked(id string) error {
	p := s.project(id)
	dir := project.ScopedFile(s.root, id, "")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "messages.json"), b, 0o600)
}

func newID() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return time.Now().UTC().Format("20060102150405.000000000")
	}
	return hex.EncodeToString(b)
}
