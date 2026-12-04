package room

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Store 持久化房间登记；按项目分组存放，房间 ID 在项目内唯一。
type Store struct {
	mu    sync.RWMutex
	path  string
	rooms map[string][]*Room
}

// NewStore 载入房间登记表；文件不存在时创建空表。
func NewStore(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	s := &Store{path: path, rooms: map[string][]*Room{}}
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, err
	}
	var list []Room
	if err := json.Unmarshal(b, &list); err != nil {
		return nil, err
	}
	for i := range list {
		r := list[i]
		s.rooms[r.ProjectID] = append(s.rooms[r.ProjectID], &r)
	}
	return s, nil
}

// List 返回项目下的房间快照，按创建时间排序。
func (s *Store) List(projectID string) []Room {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Room, 0, len(s.rooms[projectID]))
	for _, r := range s.rooms[projectID] {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt < out[j].CreatedAt })
	return out
}

// Get 返回房间快照；不存在返回 nil。
func (s *Store) Get(projectID, id string) *Room {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if r := s.lookupLocked(projectID, id); r != nil {
		cp := *r
		return &cp
	}
	return nil
}

// Create 登记新房间；ID 即 session_id，项目内不可重复。
func (s *Store) Create(projectID, id, name, topic string, members []string) (*Room, error) {
	if err := ValidateID(id); err != nil {
		return nil, err
	}
	if name == "" {
		name = id
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lookupLocked(projectID, id) != nil {
		return nil, &Error{"ROOM_CONFLICT", "房间 ID 已存在: " + id}
	}
	if len(s.rooms[projectID]) >= MaxRooms {
		return nil, &Error{"ROOM_LIMIT_REACHED", "单项目房间数量已达上限"}
	}
	r := &Room{ID: id, ProjectID: projectID, Name: name, Topic: topic, Members: members,
		CreatedAt: time.Now().UTC().Format(time.RFC3339)}
	s.rooms[projectID] = append(s.rooms[projectID], r)
	return r, s.persistLocked()
}

// Update 修改房间名称、主题、成员或归档状态；无实际变化时拒绝重复设置。
func (s *Store) Update(projectID, id string, p Patch) (*Room, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.lookupLocked(projectID, id)
	if r == nil {
		return nil, &Error{"ROOM_NOT_FOUND", "房间不存在: " + id}
	}
	changed := false
	if p.Name != nil && *p.Name != "" && *p.Name != r.Name {
		r.Name, changed = *p.Name, true
	}
	if p.Topic != nil && *p.Topic != r.Topic {
		r.Topic, changed = *p.Topic, true
	}
	if p.Members != nil && !sameMembers(r.Members, *p.Members) {
		r.Members, changed = unique(*p.Members), true
	}
	if p.Archived != nil {
		switch {
		case *p.Archived && r.ArchivedAt == "":
			r.ArchivedAt, changed = time.Now().UTC().Format(time.RFC3339), true
		case !*p.Archived && r.ArchivedAt != "":
			r.ArchivedAt, changed = "", true
		}
	}
	if !changed {
		return nil, &Error{"ROOM_NO_CHANGE", "房间设置未变化，禁止重复设置"}
	}
	return r, s.persistLocked()
}

// Ensure 在收到房间内消息时自动登记，保证 UI 能看到活跃房间。
func (s *Store) Ensure(projectID, id string) *Room {
	if ValidateID(id) != nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if r := s.lookupLocked(projectID, id); r != nil {
		cp := *r
		return &cp
	}
	if len(s.rooms[projectID]) >= MaxRooms {
		return nil
	}
	r := &Room{ID: id, ProjectID: projectID, Name: id, CreatedAt: time.Now().UTC().Format(time.RFC3339)}
	s.rooms[projectID] = append(s.rooms[projectID], r)
	_ = s.persistLocked()
	cp := *r
	return &cp
}

// MoveProject 在项目文件夹重大变更后迁移房间登记。
func (s *Store) MoveProject(oldID, newID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.rooms[oldID]) == 0 {
		return nil
	}
	for _, r := range s.rooms[oldID] {
		r.ProjectID = newID
	}
	s.rooms[newID] = append(s.rooms[newID], s.rooms[oldID]...)
	delete(s.rooms, oldID)
	return s.persistLocked()
}

func (s *Store) lookupLocked(projectID, id string) *Room {
	for _, r := range s.rooms[projectID] {
		if r.ID == id {
			return r
		}
	}
	return nil
}

func (s *Store) persistLocked() error {
	list := make([]Room, 0)
	for _, group := range s.rooms {
		for _, r := range group {
			list = append(list, *r)
		}
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].ProjectID != list[j].ProjectID {
			return list[i].ProjectID < list[j].ProjectID
		}
		return list[i].ID < list[j].ID
	})
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, b, 0o600)
}

func unique(list []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(list))
	for _, v := range list {
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

func sameMembers(a, b []string) bool {
	x, y := unique(a), unique(b)
	if len(x) != len(y) {
		return false
	}
	sort.Strings(x)
	sort.Strings(y)
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}
