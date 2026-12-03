package audit

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Store 以追加写文件保存审计与违规两条独立流。
type Store struct {
	mu         sync.Mutex
	auditPath  string
	violPath   string
	records    []Record
	violations []Violation
}

// NewStore 载入已有审计流。
func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &Store{
		auditPath: filepath.Join(dir, "audit.jsonl"),
		violPath:  filepath.Join(dir, "violations.jsonl"),
	}
	if err := s.load(s.auditPath, func(b []byte) error {
		var r Record
		if err := json.Unmarshal(b, &r); err != nil {
			return err
		}
		s.records = append(s.records, r)
		return nil
	}); err != nil {
		return nil, err
	}
	if err := s.load(s.violPath, func(b []byte) error {
		var v Violation
		if err := json.Unmarshal(b, &v); err != nil {
			return err
		}
		s.violations = append(s.violations, v)
		return nil
	}); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) load(path string, apply func([]byte) error) error {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		if err := apply(sc.Bytes()); err != nil {
			return err
		}
	}
	return sc.Err()
}

// Write 追加一条审计记录。
func (s *Store) Write(r Record) error {
	if r.ID == "" {
		r.ID = newID()
	}
	if r.At == "" {
		r.At = now()
	}
	if r.ProjectID == "" || r.Actor.VendorID == "" || r.Actor.AgentName == "" || r.Actor.KeyID == "" {
		return os.ErrInvalid
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := appendJSON(s.auditPath, r); err != nil {
		return err
	}
	s.records = append(s.records, r)
	return nil
}

// Violation 追加一条违规记录，并同时进入审计流。
func (s *Store) Violation(v Violation) error {
	if v.ID == "" {
		v.ID = newID()
	}
	if v.At == "" {
		v.At = now()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := appendJSON(s.violPath, v); err != nil {
		return err
	}
	s.violations = append(s.violations, v)
	return appendJSON(s.auditPath, v.Record)
}

// Query 按项目与条件检索审计记录，最新在前。
func (s *Store) Query(f Filter) []Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Record{}
	for i := len(s.records) - 1; i >= 0; i-- {
		r := s.records[i]
		if f.ProjectID != "" && r.ProjectID != f.ProjectID {
			continue
		}
		if f.Actor != "" && r.Actor.AgentName != f.Actor {
			continue
		}
		if f.KeyID != "" && r.Actor.KeyID != f.KeyID {
			continue
		}
		if f.Action != "" && r.Action != f.Action {
			continue
		}
		if f.Since != "" && r.At < f.Since {
			continue
		}
		if f.Until != "" && r.At > f.Until {
			continue
		}
		out = append(out, r)
		if f.Limit > 0 && len(out) >= f.Limit {
			break
		}
	}
	return out
}

// Violations 按项目返回违规记录。
func (s *Store) Violations(projectID string) []Violation {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Violation{}
	for _, v := range s.violations {
		if projectID == "" || v.ProjectID == projectID {
			out = append(out, v)
		}
	}
	return out
}

// ViolationCounts 按厂商/agent/类型聚合违规次数。
func (s *Store) ViolationCounts(projectID string) map[string]int {
	out := map[string]int{}
	for _, v := range s.Violations(projectID) {
		key := v.Actor.VendorID + "/" + v.Actor.AgentName + "/" + v.Kind
		out[key]++
	}
	return out
}

func appendJSON(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(b, '\n'))
	return err
}

func newID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return now()
	}
	return hex.EncodeToString(b)
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }
