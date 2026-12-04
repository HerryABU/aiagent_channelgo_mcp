// Package room 管理项目内的房间登记；房间 ID 即消息的 session_id。
package room

import "regexp"

// Room 是项目内的一间房，Agent 以 session_id 参与同一个房间。
type Room struct {
	ID         string   `json:"id"`
	ProjectID  string   `json:"project_id"`
	Name       string   `json:"name"`
	Topic      string   `json:"topic,omitempty"`
	Members    []string `json:"members,omitempty"`
	CreatedAt  string   `json:"created_at"`
	ArchivedAt string   `json:"archived_at,omitempty"`
}

// Patch 描述可修改字段；nil 表示保持原值。
type Patch struct {
	Name     *string
	Topic    *string
	Members  *[]string
	Archived *bool
}

// Error 是房间模块的对外错误。
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

// MaxRooms 是单个项目可登记的房间上限，避免无界增长。
const MaxRooms = 200

var idPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// ValidateID 校验房间 ID（同时作为 session_id 使用）。
func ValidateID(id string) error {
	if !idPattern.MatchString(id) {
		return &Error{"ROOM_ID_INVALID", "房间 ID 只能含字母、数字、点、下划线与连字符，长度 1-64"}
	}
	return nil
}
