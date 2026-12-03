package memory

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// Decision 是人工裁决输入；decision 取 A / B / freeze。
type Decision struct {
	ConflictID string `json:"conflict_id"`
	Decision   string `json:"decision"`
	Reason     string `json:"reason"`
	Operator   string `json:"operator"`
	Commit     string `json:"commit"`
}

func (s *Store) loadConflicts() error {
	base := filepath.Join(s.root, "conflicts", "default.json")
	b, err := os.ReadFile(base)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var list []Conflict
	if err := json.Unmarshal(b, &list); err != nil {
		return err
	}
	if len(list) > 0 {
		s.conflict["default"] = list
	}
	return nil
}

func (s *Store) conflictLocked(projectID, file string, current, incoming Fact) error {
	id := newConflictID()
	c := Conflict{
		ID: id, ProjectID: projectID, File: file,
		FactID: current.ID, Current: current, Incoming: incoming,
		DetectedAt: time.Now().UTC().Format(time.RFC3339), Status: "pending",
	}
	s.conflict[projectID] = append(s.conflict[projectID], c)
	return s.persistConflictsLocked(projectID)
}

// Conflicts 返回项目下的冲突列表。
func (s *Store) Conflicts(projectID string) []Conflict {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]Conflict{}, s.conflict[projectID]...)
}

// Decide 执行采纳 A / 采纳 B / 冻结，并生成新版本与裁决记录。
func (s *Store) Decide(d Decision) (*Fact, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d.Decision != "A" && d.Decision != "B" && d.Decision != "freeze" {
		return nil, fail("DECISION_INVALID", "裁决只能为 A / B / freeze")
	}
	if d.Reason == "" || d.Commit == "" {
		return nil, fail("DECISION_METADATA_REQUIRED", "裁决理由与对应 commit 必填")
	}
	for project, list := range s.conflict {
		for i := range list {
			c := &list[i]
			if c.ID != d.ConflictID || c.Status != "pending" {
				continue
			}
			e, err := s.readLocked(project, c.File)
			if err != nil {
				return nil, err
			}
			var result *Fact
			for j := range e.Facts {
				if e.Facts[j].ID != c.FactID {
					continue
				}
				base := e.Facts[j]
				next := base
				next.Version = base.Version + 1
				next.Commit = d.Commit
				next.AgentName = d.Operator
				next.VendorID = "workbuddy"
				next.WrittenAt = time.Now().UTC().Format(time.RFC3339)
				if d.Decision == "B" {
					next.Content = c.Incoming.Content
					next.Visibility = c.Incoming.Visibility
				}
				if d.Decision == "freeze" {
					next.Status = "frozen"
				} else {
					next.Status = "active"
					next.History = append([]Fact{withoutHistory(base), withoutHistory(c.Incoming)}, base.History...)
				}
				e.Facts[j] = next
				result = &next
			}
			if result == nil {
				return nil, fail("MEMORY_FACT_NOT_FOUND", "冲突对应的记忆条目不存在")
			}
			c.Status = "resolved"
			c.Decision = d.Decision
			c.Reason = d.Reason
			c.Operator = d.Operator
			c.Commit = d.Commit
			if err := s.persistEntryLocked(e); err != nil {
				return nil, err
			}
			if err := s.persistConflictsLocked(project); err != nil {
				return nil, err
			}
			return result, nil
		}
	}
	return nil, fail("CONFLICT_NOT_FOUND", "冲突不存在或已处置")
}

func (s *Store) persistConflictsLocked(projectID string) error {
	dir := filepath.Join(s.root, "conflicts")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s.conflict[projectID], "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "default.json"), b, 0o600)
}

func newConflictID() string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return time.Now().UTC().Format("20060102150405")
	}
	return "C-" + hex.EncodeToString(b)
}
