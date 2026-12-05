// Package hints 只负责加载、检索与统计协作契约提示词，不做业务校验。
package hints

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"sort"
	"strings"
)

// builtin 是随二进制分发的提示词基线；外部 hints_dir 只做覆盖，不再是启动必需条件。
//
//go:embed data/*.json
var builtin embed.FS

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

// Load 加载嵌入式提示词基线；dir 存在时用其中 JSON 覆盖同名场景。
// dir 为空或不存在均回退到内置库，保证单二进制可在任意目录启动。
func Load(dir string) (*Store, error) {
	s := &Store{items: map[string]Item{}, errors: map[string]string{}, stats: newStats()}
	versions := []string{}
	if err := loadInto(s, builtin, "data", &versions); err != nil {
		return nil, err
	}
	if dir != "" {
		if _, err := os.Stat(dir); err != nil {
			if !os.IsNotExist(err) {
				return nil, fmt.Errorf("读取提示词目录失败: %w", err)
			}
		} else {
			if err := loadInto(s, os.DirFS(dir), ".", &versions); err != nil {
				return nil, err
			}
		}
	}
	sort.Strings(versions)
	unique := make([]string, 0, len(versions))
	for _, v := range versions {
		if len(unique) == 0 || unique[len(unique)-1] != v {
			unique = append(unique, v)
		}
	}
	s.version = strings.Join(unique, "+")
	if s.version == "" {
		s.version = "unversioned"
	}
	return s, nil
}

// loadInto 把 fsys 下 root 内的 JSON 合入 s，并按文件收集版本号。
func loadInto(s *Store, fsys fs.FS, root string, versions *[]string) error {
	entries, err := fs.ReadDir(fsys, root)
	if err != nil {
		return fmt.Errorf("读取提示词目录失败: %w", err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		b, err := fs.ReadFile(fsys, path.Join(root, e.Name()))
		if err != nil {
			return err
		}
		var f hintFile
		if err := json.Unmarshal(b, &f); err != nil {
			return fmt.Errorf("解析提示词 %s 失败: %w", e.Name(), err)
		}
		if f.Version != "" {
			*versions = append(*versions, f.Version)
		}
		for k, v := range f.Items {
			s.items[k] = v
		}
		for k, v := range f.Errors {
			s.errors[k] = v
		}
	}
	return nil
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
