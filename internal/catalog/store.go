// Package catalog 维护 Agent 厂商登记表与接入提示词模板；只管登记与渲染，不承载消息总线逻辑。
package catalog

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Error 是目录模块对外错误，Code 供前端与提示词复用。
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

// dataset 是落盘结构；厂商、模板与系统提示词合存一个文件，写入用临时文件 + rename 保证原子性。
type dataset struct {
	Vendors   []Vendor     `json:"vendors"`
	Templates []Template   `json:"templates"`
	System    SystemPrompt `json:"system_prompt"`
}

// Store 是厂商与模板的唯一内存副本，读写都需要经过它。
type Store struct {
	mu   sync.RWMutex
	path string
	data dataset
}

// New 载入登记表；文件不存在时写入内置预置厂商，已有文件则补齐新增的预置项但不覆盖用户改动。
func New(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	s := &Store{path: path}
	b, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(b, &s.data); err != nil {
			return nil, fmt.Errorf("厂商登记表解析失败: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	added := s.seedPresets()
	if _, statErr := os.Stat(path); os.IsNotExist(statErr) || added {
		if err := s.persist(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// seedPresets 补齐缺失的内置厂商，返回是否有新增。
func (s *Store) seedPresets() bool {
	have := map[string]bool{}
	for _, v := range s.data.Vendors {
		have[v.ID] = true
	}
	added := false
	for _, p := range presets() {
		if have[p.ID] {
			continue
		}
		s.data.Vendors = append(s.data.Vendors, p)
		added = true
	}
	return added
}

// persist 对外加锁后落盘。
func (s *Store) persist() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.persistLocked()
}

// persistLocked 写临时文件再 rename，避免进程中断留下半截 JSON。
func (s *Store) persistLocked() error {
	b, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
