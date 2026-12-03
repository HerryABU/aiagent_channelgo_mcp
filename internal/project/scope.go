// Package project 实现项目第一维度：三重标识解析、授权校验与活表隔离辅助。
package project

import (
	"path/filepath"
	"regexp"
)

// Error 携带项目维度的对外错误码。
type Error struct {
	Code, Message string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

var projectPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)

// ScopedFile 返回项目隔离的文件路径；projectID 是规范化后的 Folder。
func ScopedFile(root, projectID, name string) string {
	return filepath.Join(root, projectID, name)
}
