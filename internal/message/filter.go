package message

// Filter 是拉取与订阅共用的过滤条件。
type Filter struct {
	Domain         string
	SessionID      string
	Types          []string
	Agents         []string
	SinceTS        string
	AfterSeq       int64
	Limit          int
	Order          string
	IncludePrivate bool
	Detail         string
	ViewerAgent    string
}

// Match 判断信封是否满足过滤条件（可见性由 Store 单独判定）。
func (f Filter) Match(e *Envelope) bool {
	if f.Domain != "" && e.Domain != f.Domain {
		return false
	}
	if f.SessionID != "" && e.SessionID != f.SessionID {
		return false
	}
	if f.AfterSeq > 0 && e.Cursor <= f.AfterSeq {
		return false
	}
	if f.SinceTS != "" && e.TS < f.SinceTS {
		return false
	}
	if len(f.Types) > 0 && !contains(f.Types, e.Type) {
		return false
	}
	if len(f.Agents) > 0 && !contains(f.Agents, e.Sender.AgentName) {
		return false
	}
	return true
}

func contains(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}
