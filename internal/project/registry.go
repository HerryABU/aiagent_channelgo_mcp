package project

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Registry 管理项目三重标识；落盘只存元数据，不存业务内容。
type Registry struct {
	mu       sync.RWMutex
	path     string
	projects map[string]*Project
}

// NewRegistry 载入项目登记表；首次运行写入 default 项目。
func NewRegistry(path string) (*Registry, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	r := &Registry{path: path, projects: map[string]*Project{}}
	b, err := os.ReadFile(path)
	if err == nil {
		var list []Project
		if err := json.Unmarshal(b, &list); err != nil {
			return nil, err
		}
		for i := range list {
			r.projects[list[i].Folder] = &list[i]
		}
		return r, nil
	}
	if !os.IsNotExist(err) {
		return nil, err
	}
	r.projects["default"] = &Project{
		Folder: "default", Name: "default", Aliases: []string{"默认项目"},
		OldNames: []string{}, CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	return r, r.persistLocked()
}

// List 按文件夹返回项目快照。
func (r *Registry) List() []Project {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Project, 0, len(r.projects))
	for _, p := range r.projects {
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Folder < out[j].Folder })
	return out
}

// Create 新建项目；文件夹、名称与别名均需全局唯一。
func (r *Registry) Create(folder, name string, aliases []string) (*Project, error) {
	if !projectPattern.MatchString(folder) {
		return nil, &Error{"PROJECT_FOLDER_INVALID", "项目文件夹只能含字母、数字、点、下划线与连字符"}
	}
	if err := validateLabels(append([]string{name}, aliases...)); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.projects[folder] != nil {
		return nil, &Error{"PROJECT_CONFLICT", "项目文件夹已存在"}
	}
	for _, label := range append([]string{name}, aliases...) {
		if owner := r.ownerLocked(label); owner != nil {
			return nil, &Error{"PROJECT_CONFLICT", "项目标识已被占用: " + label}
		}
	}
	p := &Project{Folder: folder, Name: name, Aliases: unique(aliases), OldNames: []string{},
		CreatedAt: time.Now().UTC().Format(time.RFC3339)}
	r.projects[folder] = p
	return p, r.persistLocked()
}

// Rename 修改项目名称，旧名称与旧别名进入兼容列表（最多保留 3 个）。
func (r *Registry) Rename(identifier, newName string) (*Project, error) {
	if err := validateLabels([]string{newName}); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	p, _, err := r.findLocked(identifier)
	if err != nil {
		return nil, err
	}
	if owner := r.ownerLocked(newName); owner != nil && owner.Folder != p.Folder {
		return nil, &Error{"PROJECT_CONFLICT", "新名称已被其它项目占用"}
	}
	oldLabels := append([]string{p.Name}, p.Aliases...)
	p.Name = newName
	archiveLocked(p, oldLabels...)
	return p, r.persistLocked()
}

// SetAliases 修改项目别名，被移除的旧别名进入兼容列表。
func (r *Registry) SetAliases(identifier string, aliases []string) (*Project, error) {
	if err := validateLabels(aliases); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	p, _, err := r.findLocked(identifier)
	if err != nil {
		return nil, err
	}
	clean := unique(aliases)
	for _, label := range clean {
		if owner := r.ownerLocked(label); owner != nil && owner.Folder != p.Folder {
			return nil, &Error{"PROJECT_CONFLICT", "别名已被其它项目占用: " + label}
		}
	}
	old := p.Aliases
	p.Aliases = clean
	archiveLocked(p, old...)
	return p, r.persistLocked()
}

func (r *Registry) persistLocked() error {
	list := make([]Project, 0, len(r.projects))
	for _, p := range r.projects {
		list = append(list, *p)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Folder < list[j].Folder })
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(r.path, b, 0o600)
}
