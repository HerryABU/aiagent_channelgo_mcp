package memory

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Store 按项目与分片文件管理公共记忆。
type Store struct {
	mu       sync.RWMutex
	root     string
	idx      Index
	conflict map[string][]Conflict
}

// NewStore 载入或初始化 .pubcodex。
func NewStore(root string) (*Store, error) {
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, err
	}
	s := &Store{root: root, conflict: map[string][]Conflict{}}
	idxPath := filepath.Join(root, "index.json")
	b, err := os.ReadFile(idxPath)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, err
		}
		s.idx = defaultIndex()
		if err := s.persistIndex(); err != nil {
			return nil, err
		}
		if err := s.seed(); err != nil {
			return nil, err
		}
	} else if err := json.Unmarshal(b, &s.idx); err != nil {
		return nil, err
	}
	if err := s.loadConflicts(); err != nil {
		return nil, err
	}
	return s, nil
}

func defaultIndex() Index {
	return Index{
		Version: "v0.1.0", MaxFactsPerFile: 20,
		AllowedDirs: []string{"facts/project", "facts/collaboration", "facts/operations", "conflicts"},
		AllowedFiles: []string{
			"facts/project/overview.json", "facts/collaboration/identity.json",
			"facts/collaboration/messages.json", "facts/operations/discipline.json",
			"conflicts/default.json",
		},
	}
}

func (s *Store) seed() error {
	entry := EntryFile{ProjectID: "default", File: "facts/project/overview.json", Facts: []Fact{{
		ID: "project.charter", Version: 1, VendorID: "workbuddy", AgentName: "WorkBuddy",
		WrittenAt: time.Now().UTC().Format(time.RFC3339), Commit: "00c01ca",
		Visibility: Visibility{Domains: []string{"default"}}, Status: "active",
		Content: "channelgo 是 Agent 之间的通信总线；公共记忆只存共识，身份三元组随消息与提交同行。",
	}}}
	if err := s.persistEntryLocked(&entry); err != nil {
		return err
	}
	for _, name := range s.idx.AllowedFiles[1:] {
		if filepath.Dir(name) == "conflicts" {
			continue
		}
		e := EntryFile{ProjectID: "default", File: name, Facts: []Fact{}}
		if err := s.persistEntryLocked(&e); err != nil {
			return err
		}
	}
	return nil
}

// Write 写入一条记忆；版本不匹配时生成冲突而不静默覆盖。
func (s *Store) Write(req WriteRequest) (*Fact, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, err := s.readLocked(req.ProjectID, req.File)
	if err != nil {
		return nil, err
	}
	max := s.idx.MaxFactsPerFile
	if max < 1 {
		max = 20
	}
	if err := ValidateWrite(s.idx, req, current, max); err != nil {
		return nil, err
	}
	incoming := Fact{
		ID: req.FactID, Version: req.ExpectedVersion + 1, VendorID: req.VendorID,
		AgentName: req.AgentName, WrittenAt: time.Now().UTC().Format(time.RFC3339),
		Commit: req.Commit, Visibility: req.Visibility, Status: "active", Content: req.Content,
	}
	for i := range current.Facts {
		if current.Facts[i].ID != req.FactID {
			continue
		}
		old := current.Facts[i]
		if req.ExpectedVersion != old.Version {
			incoming.Version = old.Version + 1
			if err := s.conflictLocked(req.ProjectID, req.File, old, incoming); err != nil {
				return nil, err
			}
			return nil, fail("MEMORY_CONFLICT", "版本冲突，已挂起待裁决，不得静默覆盖")
		}
		incoming.History = append([]Fact{withoutHistory(old)}, old.History...)
		current.Facts[i] = incoming
		return &incoming, s.persistEntryLocked(current)
	}
	current.Facts = append(current.Facts, incoming)
	return &incoming, s.persistEntryLocked(current)
}

// SetStatus 标记条目为有效/冻结/待裁决/归档。
func (s *Store) SetStatus(projectID, file, factID, status string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, err := s.readLocked(projectID, file)
	if err != nil {
		return err
	}
	for i := range e.Facts {
		if e.Facts[i].ID == factID {
			e.Facts[i].Status = status
			return s.persistEntryLocked(e)
		}
	}
	return fail("MEMORY_FACT_NOT_FOUND", "记忆条目不存在")
}

// SetVisibility 修改条目可见范围。
func (s *Store) SetVisibility(projectID, file, factID string, v Visibility) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, err := s.readLocked(projectID, file)
	if err != nil {
		return err
	}
	for i := range e.Facts {
		if e.Facts[i].ID == factID {
			e.Facts[i].Visibility = v
			return s.persistEntryLocked(e)
		}
	}
	return fail("MEMORY_FACT_NOT_FOUND", "记忆条目不存在")
}

// MoveProject 迁移 .pubcodex 项目分片目录；文件夹变更属于重大变更。
func (s *Store) MoveProject(oldID, newID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	oldDir, newDir := filepath.Join(s.root, oldID), filepath.Join(s.root, newID)
	if _, err := os.Stat(newDir); err == nil {
		return fmt.Errorf("目标记忆目录已存在: %s", newDir)
	} else if !os.IsNotExist(err) {
		return err
	}
	moved := true
	if err := os.Rename(oldDir, newDir); err != nil {
		if os.IsNotExist(err) {
			moved = false
		} else {
			return err
		}
	}
	for i := range s.conflict[oldID] {
		s.conflict[oldID][i].ProjectID = newID
	}
	s.conflict[newID] = append(s.conflict[newID], s.conflict[oldID]...)
	delete(s.conflict, oldID)
	if moved {
		err := filepath.Walk(newDir, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() || filepath.Ext(path) != ".json" {
				return err
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			var e EntryFile
			if err := json.Unmarshal(b, &e); err != nil {
				return err
			}
			e.ProjectID = newID
			b, err = json.MarshalIndent(e, "", "  ")
			if err != nil {
				return err
			}
			return os.WriteFile(path, b, 0o600)
		})
		if err != nil {
			return err
		}
	}
	return s.persistConflictsLocked(newID)
}
