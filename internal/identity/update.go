package identity

import "strings"

// UpdateRequest 是管理端手动修改 key 的输入；nil 字段表示保持原值。
type UpdateRequest struct {
	Name          *string   `json:"name"`
	VendorID      *string   `json:"vendor_id"`
	AgentName     *string   `json:"agent_name"`
	Domain        *string   `json:"domain"`
	Projects      *[]string `json:"projects"`
	Channels      *[]string `json:"channels"`
	Rooms         *[]string `json:"rooms"`
	MaxConcurrent *int      `json:"max_concurrent"`
	RatePerSec    *int      `json:"rate_per_sec"`
	Secret        *string   `json:"secret"`
}

// ValidateSecret 校验自定义 key 明文：16-128 字符且不含空白。
func ValidateSecret(secret string) error {
	s := strings.TrimSpace(secret)
	if len(s) < 16 || len(s) > 128 {
		return fail("KEY_SECRET_INVALID", "自定义 key 长度需在 16-128 字符之间")
	}
	if strings.ContainsAny(s, " \t\r\n") {
		return fail("KEY_SECRET_INVALID", "自定义 key 不能包含空白字符")
	}
	return nil
}

// Get 返回单个 key 记录副本；不存在返回 nil。
func (r *Registry) Get(id string) *KeyRecord {
	r.mu.RLock()
	defer r.mu.RUnlock()
	rec := r.keys[id]
	if rec == nil {
		return nil
	}
	cp := *rec
	return &cp
}

// Update 手动修改 key 的名称、归属、项目、房间与限流规则，可重置为自定义明文。
// 返回更新后的记录与本次生效的新明文（未改明文时为空）。
func (r *Registry) Update(id string, req UpdateRequest) (*KeyRecord, string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec := r.keys[id]
	if rec == nil {
		return nil, "", fail("KEY_NOT_FOUND", "key 不存在")
	}
	changed := false
	if req.Name != nil && *req.Name != "" && *req.Name != rec.Name {
		rec.Name, changed = *req.Name, true
	}
	if req.VendorID != nil && *req.VendorID != "" && *req.VendorID != rec.VendorID {
		rec.VendorID, changed = *req.VendorID, true
	}
	if req.AgentName != nil && *req.AgentName != "" && *req.AgentName != rec.AgentName {
		rec.AgentName, changed = *req.AgentName, true
	}
	if req.Domain != nil && *req.Domain != "" && *req.Domain != rec.Domain {
		rec.Domain, changed = *req.Domain, true
	}
	if req.Projects != nil && len(*req.Projects) > 0 && !sameSet(rec.Projects, *req.Projects) {
		rec.Projects, changed = uniqueList(*req.Projects), true
	}
	if req.Channels != nil && !sameSet(rec.Channels, *req.Channels) {
		rec.Channels, changed = uniqueList(*req.Channels), true
	}
	if req.Rooms != nil && !sameSet(rec.Rooms, *req.Rooms) {
		rec.Rooms, changed = uniqueList(*req.Rooms), true
	}
	if req.MaxConcurrent != nil && *req.MaxConcurrent > 0 && *req.MaxConcurrent != rec.MaxConcurrent {
		rec.MaxConcurrent, changed = *req.MaxConcurrent, true
	}
	if req.RatePerSec != nil && *req.RatePerSec >= 0 && *req.RatePerSec != rec.RatePerSec {
		rec.RatePerSec, changed = *req.RatePerSec, true
	}
	secret := ""
	if req.Secret != nil {
		s := strings.TrimSpace(*req.Secret)
		if s != "" && Hash(s) != rec.SecretHash {
			if err := ValidateSecret(s); err != nil {
				return nil, "", err
			}
			delete(r.byHash, rec.SecretHash)
			rec.SecretHash = Hash(s)
			rec.LastFour = LastFour(s)
			r.byHash[rec.SecretHash] = id
			secret, changed = s, true
		}
	}
	if !changed {
		return nil, "", fail("KEY_NO_CHANGE", "key 设置未变化，禁止重复设置")
	}
	cp := *rec
	return &cp, secret, r.persistLocked()
}

func uniqueList(list []string) []string {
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

func sameSet(a, b []string) bool {
	x, y := uniqueList(a), uniqueList(b)
	if len(x) != len(y) {
		return false
	}
	index := map[string]bool{}
	for _, v := range x {
		index[v] = true
	}
	for _, v := range y {
		if !index[v] {
			return false
		}
	}
	return true
}
