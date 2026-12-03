// Package hints 只负责加载、检索与统计协作契约提示词，不做业务校验。
package hints

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Item 是单个场景的提示词，brief/full 两档都必须覆盖必需项。
type Item struct {
	Brief string `json:"brief"`
	Full  string `json:"full"`
}

type hintFile struct {
	Version string            `json:"version"`
	Items   map[string]Item   `json:"items"`
	Errors  map[string]string `json:"errors"`
}

// Store 是已加载的提示词库快照。
type Store struct {
	version string
	items   map[string]Item
	errors  map[string]string
	stats   *Stats
}

// Load 读取目录下按场景分文件存放的提示词；目录内禁止巨型单文件由纪律校验负责。
func Load(dir string) (*Store, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("读取提示词目录失败: %w", err)
	}
	s := &Store{items: map[string]Item{}, errors: map[string]string{}, stats: newStats()}
	versions := []string{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		var f hintFile
		if err := json.Unmarshal(b, &f); err != nil {
			return nil, fmt.Errorf("解析提示词 %s 失败: %w", e.Name(), err)
		}
		if f.Version != "" {
			versions = append(versions, f.Version)
		}
		for k, v := range f.Items {
			s.items[k] = v
		}
		for k, v := range f.Errors {
			s.errors[k] = v
		}
	}
	sort.Strings(versions)
	s.version = strings.Join(versions, "+")
	if s.version == "" {
		s.version = "unversioned"
	}
	return s, nil
}

// Version 返回提示词库完整版本号（无论开关如何都应回显）。
func (s *Store) Version() string { return s.version }

// Text 返回指定场景与详略档位的提示词正文。
func (s *Store) Text(scene, mode string) string {
	it, ok := s.items[scene]
	if !ok {
		return ""
	}
	if mode == "brief" {
		return it.Brief
	}
	return it.Full
}

// ErrorHint 返回错误码对应的可执行修正提示；sysprompt=0 时仍必须下发。
func (s *Store) ErrorHint(code string) string { return s.errors[code] }

// Bundle 按开关组装 response.data.hints。
func (s *Store) Bundle(sw Switch, mode string, scenes ...string) map[string]string {
	out := map[string]string{}
	if !sw.Enabled {
		return out
	}
	for _, scene := range scenes {
		if sw.IsOff(scene) {
			continue
		}
		if text := s.Text(scene, mode); text != "" {
			out[scene] = text
			s.stats.hit(scene)
		}
	}
	return out
}

// WithError 把最小修正提示附加到 hints（即使 sysprompt=0）。
func (s *Store) WithError(h map[string]string, code string) map[string]string {
	if h == nil {
		h = map[string]string{}
	}
	if text := s.ErrorHint(code); text != "" {
		h["error"] = text
	}
	return h
}

// Scenes 返回当前生效的全部场景名，供管理端提示词页展示。
func (s *Store) Scenes() []string {
	out := make([]string, 0, len(s.items))
	for k := range s.items {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
