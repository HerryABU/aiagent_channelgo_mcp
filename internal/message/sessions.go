package message

import "sort"

// SessionStat 是某房间（session_id）的活跃度统计，供房间列表展示。
type SessionStat struct {
	SessionID string   `json:"session_id"`
	Count     int      `json:"count"`
	LastAt    string   `json:"last_at"`
	LastType  string   `json:"last_type"`
	Agents    []string `json:"agents"`
}

// Sessions 按 session_id 聚合项目内的消息统计，按最近活跃时间倒序。
func (s *Store) Sessions(projectID string) []SessionStat {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p := s.projects[projectID]
	if p == nil {
		return nil
	}
	index := map[string]*SessionStat{}
	for _, env := range p.Messages {
		if env.SessionID == "" {
			continue
		}
		stat := index[env.SessionID]
		if stat == nil {
			stat = &SessionStat{SessionID: env.SessionID}
			index[env.SessionID] = stat
		}
		stat.Count++
		if env.AcceptedAt > stat.LastAt {
			stat.LastAt = env.AcceptedAt
			stat.LastType = env.Type
		}
		if !hasAgent(stat.Agents, env.Sender.AgentName) {
			stat.Agents = append(stat.Agents, env.Sender.AgentName)
		}
	}
	out := make([]SessionStat, 0, len(index))
	for _, stat := range index {
		sort.Strings(stat.Agents)
		out = append(out, *stat)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastAt > out[j].LastAt })
	return out
}

func hasAgent(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}
