package message

// Error 携带消息契约的对外错误码。
type Error struct {
	Code, Message string
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

func fail(code, msg string) error { return &Error{Code: code, Message: msg} }
