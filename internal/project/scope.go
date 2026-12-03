// Package project 实现项目第一维度：显式声明、授权校验与活表隔离辅助。
package project

import (
	"aiagent_channelgo_mcp/internal/identity"
	"path/filepath"
	"regexp"
	"strings"
)

// Error 携带项目维度的对外错误码。
type Error struct {
	Code, Message string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

var projectPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)

// Resolve 校验请求头与请求体中的 project_id，返回最终项目 ID。
func Resolve(rec *identity.KeyRecord, headerID, bodyID string) (string, error) {
	headerID = strings.TrimSpace(headerID)
	bodyID = strings.TrimSpace(bodyID)
	if headerID == "" && bodyID == "" {
		return "", &Error{"PROJECT_MISSING", "请求必须携带 X-Project-Id 或 body.project_id"}
	}
	if headerID != "" && bodyID != "" && headerID != bodyID {
		return "", &Error{"PROJECT_MISMATCH", "X-Project-Id 与 body.project_id 不一致"}
	}
	id := headerID
	if id == "" {
		id = bodyID
	}
	if !projectPattern.MatchString(id) {
		return "", &Error{"PROJECT_INVALID", "project_id 格式非法"}
	}
	for _, allowed := range rec.Projects {
		if allowed == id {
			return id, nil
		}
	}
	return "", &Error{"PROJECT_FORBIDDEN", "key 未授权该项目"}
}

// ScopedFile 返回项目隔离的文件路径，项目 ID 已通过正则校验。
func ScopedFile(root, projectID, name string) string {
	return filepath.Join(root, projectID, name)
}
