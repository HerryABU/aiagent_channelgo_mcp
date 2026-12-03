package memory

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
)

// Index 返回当前分片登记快照。
func (s *Store) Index() Index { return s.idx }

// Read 读取一个分片文件。
func (s *Store) Read(projectID, file string) (*EntryFile, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.readLocked(projectID, file)
}

func (s *Store) readLocked(projectID, file string) (*EntryFile, error) {
	b, err := os.ReadFile(filepath.Join(s.root, projectID, filepath.FromSlash(file)))
	if err != nil {
		if os.IsNotExist(err) {
			return &EntryFile{ProjectID: projectID, File: file, Facts: []Fact{}}, nil
		}
		return nil, err
	}
	var e EntryFile
	if err := json.Unmarshal(b, &e); err != nil {
		return nil, err
	}
	return &e, nil
}

// List 返回项目下所有分片文件，按路径排序。
func (s *Store) List(projectID string) ([]EntryFile, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	base := filepath.Join(s.root, projectID)
	if _, err := os.Stat(base); os.IsNotExist(err) {
		return nil, nil
	}
	var out []EntryFile
	err := filepath.Walk(base, func(path string, info os.FileInfo, err error) error {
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
		out = append(out, e)
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].File < out[j].File })
	return out, err
}

func withoutHistory(f Fact) Fact {
	f.History = nil
	return f
}

func (s *Store) persistEntryLocked(e *EntryFile) error {
	dir := filepath.Join(s.root, e.ProjectID, filepath.Dir(e.File))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.root, e.ProjectID, filepath.FromSlash(e.File)), b, 0o600)
}

func (s *Store) persistIndex() error {
	b, err := json.MarshalIndent(s.idx, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.root, "index.json"), b, 0o600)
}
