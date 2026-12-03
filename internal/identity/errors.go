package identity

// Error 携带对外错误码，供 HTTP 层直接映射到 FR-H6 响应。
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// CodeOf 从错误链中取错误码；非 Error 返回空串。
func CodeOf(err error) string {
	if err == nil {
		return ""
	}
	if e, ok := err.(*Error); ok {
		return e.Code
	}
	return ""
}

func fail(code, msg string) error { return &Error{Code: code, Message: msg} }
