package project

import (
	"aiagent_channelgo_mcp/internal/identity"
	"strings"
	"unicode/utf8"
)

// normalizeIdentifier 允许使用文件夹路径形式，如 ./foo/ 或 projects/foo。
func normalizeIdentifier(id string) string {
	s := strings.TrimSpace(id)
	s = strings.TrimSuffix(s, "/")
	s = strings.TrimPrefix(s, "./")
	if i := strings.LastIndexAny(s, "/\\"); i >= 0 {
		s = s[i+1:]
	}
	return s
}

func validateLabels(labels []string) error {
	for _, label := range labels {
		label = strings.TrimSpace(label)
		if label == "" || utf8.RuneCountInString(label) > 64 || strings.ContainsAny(label, "/\\\r\n\t") {
			return &Error{"PROJECT_LABEL_INVALID", "项目名/别名不能为空、含路径分隔符或超过 64 字"}
		}
	}
	return nil
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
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

func unique(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

// ownerLocked 查找占用某个标识的项目；调用方需持有锁。
func (r *Registry) ownerLocked(label string) *Project {
	for _, p := range r.projects {
		if p.DeletedAt != "" {
			continue
		}
		if p.Folder == label || p.Name == label || contains(p.Aliases, label) || contains(p.OldNames, label) {
			return p
		}
	}
	return nil
}

// findLocked 依次按文件夹、名称、别名、旧标识匹配；调用方需持有锁。
func (r *Registry) findLocked(identifier string) (*Project, bool, error) {
	label := normalizeIdentifier(identifier)
	if p := r.projects[label]; p != nil && p.DeletedAt == "" {
		return p, false, nil
	}
	for _, p := range r.projects {
		if p.DeletedAt != "" {
			continue
		}
		if p.Name == label || contains(p.Aliases, label) {
			return p, false, nil
		}
	}
	for _, p := range r.projects {
		if p.DeletedAt != "" {
			continue
		}
		if contains(p.OldNames, label) {
			return p, true, nil
		}
	}
	return nil, false, &Error{"PROJECT_NOT_FOUND", "项目标识不存在: " + identifier}
}

// ResolveIdentifier 把一个名称、别名、文件夹路径或旧标识解析为项目。
func (r *Registry) ResolveIdentifier(identifier string) (*Project, bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.findLocked(identifier)
}

// Resolve 校验请求中的项目标识，返回规范化项目与是否使用了旧标识。
// 存储的 project_id 始终是 Folder，因此改名不影响活表隔离。
func Resolve(rec *identity.KeyRecord, reg *Registry, headerID, bodyID string) (*Project, bool, error) {
	headerID = strings.TrimSpace(headerID)
	bodyID = strings.TrimSpace(bodyID)
	if headerID == "" && bodyID == "" {
		return nil, false, &Error{"PROJECT_MISSING", "请求必须携带 X-Project-Id 或 body.project_id"}
	}
	if headerID != "" && bodyID != "" && headerID != bodyID {
		return nil, false, &Error{"PROJECT_MISMATCH", "X-Project-Id 与 body.project_id 不一致"}
	}
	id := headerID
	if id == "" {
		id = bodyID
	}
	p, oldUsed, err := reg.ResolveIdentifier(id)
	if err != nil {
		return nil, false, err
	}
	for _, allowed := range rec.Projects {
		if allowed == p.Folder {
			return p, oldUsed, nil
		}
	}
	return nil, false, &Error{"PROJECT_FORBIDDEN", "key 未授权该项目"}
}

// archiveLocked 记录旧标识并只保留最近 3 个；调用方需在改名后调用。
func archiveLocked(p *Project, labels ...string) {
	current := map[string]bool{p.Folder: true, p.Name: true}
	for _, a := range p.Aliases {
		current[a] = true
	}
	for _, label := range labels {
		n := normalizeIdentifier(label)
		if n == "" || current[n] || contains(p.OldNames, n) {
			continue
		}
		p.OldNames = append(p.OldNames, n)
	}
	if len(p.OldNames) > MaxOldNames {
		p.OldNames = p.OldNames[len(p.OldNames)-MaxOldNames:]
	}
}
