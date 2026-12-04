package gitstat

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Binding 把项目文件夹绑定到磁盘上的具体仓库路径，用于探测不到时显式指定。
type Binding struct {
	Folder    string `json:"folder"`
	Path      string `json:"path"`
	RepoRoot  string `json:"repo_root,omitempty"`
	Origin    string `json:"origin,omitempty"`
	UpdatedAt string `json:"updated_at"`
}

// BindingStore 以单个 JSON 文件持久化「项目 → 仓库路径」绑定。
type BindingStore struct {
	path  string
	mu    sync.RWMutex
	items map[string]Binding
}

// NewBindingStore 读取已有绑定；文件缺失时返回空存储，不创建文件。
func NewBindingStore(path string) (*BindingStore, error) {
	s := &BindingStore{path: path, items: map[string]Binding{}}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if len(strings.TrimSpace(string(b))) == 0 {
		return s, nil
	}
	var list []Binding
	if err := json.Unmarshal(b, &list); err != nil {
		return nil, err
	}
	for _, item := range list {
		if item.Folder != "" && item.Path != "" {
			s.items[item.Folder] = item
		}
	}
	return s, nil
}

// All 返回按文件夹排序的绑定快照。
func (s *BindingStore) All() []Binding {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return sortedLimit(s.items)
}

// Get 返回项目的绑定路径，未绑定返回空串。
func (s *BindingStore) Get(folder string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.items[folder].Path
}

// Seed 写入来自配置文件的绑定：运维显式声明，不做仓库校验（路径可能稍后才出现）。
func (s *BindingStore) Seed(folder, path string) error {
	folder, path = strings.TrimSpace(folder), strings.TrimSpace(path)
	if folder == "" || path == "" {
		return errors.New("folder 与 path 都不能为空")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.items[folder]; ok {
		return nil
	}
	s.items[folder] = Binding{Folder: folder, Path: path, Origin: "config", UpdatedAt: time.Now().Format(time.RFC3339)}
	return s.saveLocked()
}

// Set 校验并保存绑定：路径必须存在且落在 git 仓库内，拒绝把绑定指到不存在的地方。
func (s *BindingStore) Set(folder, path, origin string) (Binding, error) {
	folder = strings.TrimSpace(folder)
	if folder == "" {
		return Binding{}, errors.New("folder 不能为空")
	}
	probe := Detect(path)
	if !probe.IsRepo {
		reason := probe.Reason
		if reason == "" {
			reason = "该路径不在 git 仓库内"
		}
		return Binding{}, errors.New(reason)
	}
	item := Binding{Folder: folder, Path: probe.Path, RepoRoot: probe.RepoRoot, Origin: origin, UpdatedAt: time.Now().Format(time.RFC3339)}
	s.mu.Lock()
	s.items[folder] = item
	err := s.saveLocked()
	s.mu.Unlock()
	if err != nil {
		return Binding{}, err
	}
	return item, nil
}

// Delete 解绑；未绑定时直接返回。
func (s *BindingStore) Delete(folder string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.items[folder]; !ok {
		return nil
	}
	delete(s.items, folder)
	return s.saveLocked()
}

// saveLocked 先写临时文件再原子替换；调用方必须已持有写锁。
func (s *BindingStore) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(sortedLimit(s.items), "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".new"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// sortedLimit 把 map 转成按文件夹排序的切片，避免绑定表顺序抖动。
func sortedLimit(items map[string]Binding) []Binding {
	out := make([]Binding, 0, len(items))
	for _, item := range items {
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Folder < out[j].Folder })
	return out
}
