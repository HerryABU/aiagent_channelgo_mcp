package audit

import "sync"

// LogLine 是一条系统运行日志，供统一日志窗口展示。
type LogLine struct {
	At      string `json:"at"`
	Level   string `json:"level"`
	Source  string `json:"source"`
	Message string `json:"message"`
}

// LogBuffer 保存最近的系统日志，容量固定，避免无界增长。
type LogBuffer struct {
	mu    sync.Mutex
	lines []LogLine
}

// NewLogBuffer 创建容量 500 的日志缓冲。
func NewLogBuffer() *LogBuffer { return &LogBuffer{} }

// Add 追加一条系统日志。
func (b *LogBuffer) Add(level, source, message string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lines = append(b.lines, LogLine{At: now(), Level: level, Source: source, Message: message})
	if len(b.lines) > 500 {
		b.lines = b.lines[len(b.lines)-500:]
	}
}

// Latest 返回最近 n 条日志（最新在前）。
func (b *LogBuffer) Latest(n int) []LogLine {
	b.mu.Lock()
	defer b.mu.Unlock()
	if n < 1 || n > len(b.lines) {
		n = len(b.lines)
	}
	out := make([]LogLine, 0, n)
	for i := len(b.lines) - n; i < len(b.lines); i++ {
		out = append(out, b.lines[i])
	}
	return out
}
