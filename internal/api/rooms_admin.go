package api

import (
	"aiagent_channelgo_mcp/internal/identity"
	"aiagent_channelgo_mcp/internal/message"
	"aiagent_channelgo_mcp/internal/room"
	"encoding/json"
	"net/http"
	"sort"
)

// roomView 是房间登记与消息活跃度的合并视图。
type roomView struct {
	room.Room
	Count    int      `json:"count"`
	LastAt   string   `json:"last_at,omitempty"`
	LastType string   `json:"last_type,omitempty"`
	Agents   []string `json:"agents,omitempty"`
	Auto     bool     `json:"auto"`
}

func (s *Server) roomsList(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	pid := r.URL.Query().Get("project_id")
	if pid == "" {
		pid = "default"
	}
	index := map[string]message.SessionStat{}
	for _, st := range s.store.Sessions(pid) {
		index[st.SessionID] = st
	}
	seen := map[string]bool{}
	items := make([]roomView, 0)
	for _, reg := range s.rooms.List(pid) {
		v := roomView{Room: reg}
		if st, ok := index[reg.ID]; ok {
			v.Count, v.LastAt, v.LastType, v.Agents = st.Count, st.LastAt, st.LastType, st.Agents
		}
		seen[reg.ID] = true
		items = append(items, v)
	}
	for _, st := range s.store.Sessions(pid) {
		if seen[st.SessionID] {
			continue
		}
		items = append(items, roomView{
			Room:  room.Room{ID: st.SessionID, ProjectID: pid, Name: st.SessionID},
			Count: st.Count, LastAt: st.LastAt, LastType: st.LastType, Agents: st.Agents, Auto: true,
		})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].LastAt != items[j].LastAt {
			return items[i].LastAt > items[j].LastAt
		}
		return items[i].ID < items[j].ID
	})
	ok(w, trace, map[string]any{"project_id": pid, "items": items, "count": len(items)})
}

func (s *Server) createRoom(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	if !requireRole(w, r, "admin", "ops") || !requireConfirmWrite(w, r) {
		return
	}
	var req struct {
		ProjectID string   `json:"project_id"`
		ID        string   `json:"id"`
		Name      string   `json:"name"`
		Topic     string   `json:"topic"`
		Members   []string `json:"members"`
	}
	_ = json.Unmarshal(bodyBytes(r), &req)
	if req.ProjectID == "" {
		req.ProjectID = "default"
	}
	created, err := s.rooms.Create(req.ProjectID, req.ID, req.Name, req.Topic, req.Members)
	if err != nil {
		bad(w, trace, statusOf(codeOf(err)), codeOf(err), err.Error(), nil)
		return
	}
	s.adminAudit(r, "room.create", map[string]any{"project_id": created.ProjectID, "room_id": created.ID})
	ok(w, trace, created)
}

func (s *Server) updateRoom(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	if !requireRole(w, r, "admin", "ops") || !requireConfirmWrite(w, r) {
		return
	}
	var req struct {
		ProjectID string    `json:"project_id"`
		ID        string    `json:"id"`
		Name      *string   `json:"name"`
		Topic     *string   `json:"topic"`
		Members   *[]string `json:"members"`
		Archived  *bool     `json:"archived"`
	}
	_ = json.Unmarshal(bodyBytes(r), &req)
	if req.ProjectID == "" {
		req.ProjectID = "default"
	}
	updated, err := s.rooms.Update(req.ProjectID, req.ID, room.Patch{
		Name: req.Name, Topic: req.Topic, Members: req.Members, Archived: req.Archived,
	})
	if err != nil {
		bad(w, trace, statusOf(codeOf(err)), codeOf(err), err.Error(), nil)
		return
	}
	s.adminAudit(r, "room.update", map[string]any{"project_id": updated.ProjectID, "room_id": updated.ID})
	ok(w, trace, updated)
}

func (s *Server) roomDetail(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	q := r.URL.Query()
	pid := q.Get("project_id")
	if pid == "" {
		pid = "default"
	}
	id := q.Get("room_id")
	reg := s.rooms.Get(pid, id)
	if reg == nil {
		bad(w, trace, http.StatusNotFound, "ROOM_NOT_FOUND", "房间不存在或尚未登记", nil)
		return
	}
	items, more := s.store.Query(pid, message.Filter{
		SessionID: id, Limit: queryLimit(r, 200), Order: "asc",
	})
	ok(w, trace, map[string]any{"room": reg, "items": items, "count": len(items), "has_more": more})
}

// allowRoom 按 key 绑定的房间做访问控制；未绑定房间的 key 不受限制。
func (s *Server) allowRoom(rec *identity.KeyRecord, sessionID string) error {
	if len(rec.Rooms) == 0 {
		return nil
	}
	if sessionID == "" {
		return &room.Error{Code: "ROOM_REQUIRED", Message: "该 key 已绑定房间，请求必须指定 session_id"}
	}
	for _, id := range rec.Rooms {
		if id == sessionID {
			return nil
		}
	}
	return &room.Error{Code: "ROOM_FORBIDDEN", Message: "该 key 未被授权访问房间: " + sessionID}
}
