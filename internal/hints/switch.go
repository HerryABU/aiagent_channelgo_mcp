package hints

import "net/http"

// Switch 表示一次请求的提示词投递开关。
// 默认开启，仅当 X-SysPrompt 精确等于 "0" 时全局关闭。
type Switch struct {
	Enabled bool
	off     map[string]bool
}

// ParseSwitch 解析提示词开关请求头（FR-X19~X22）。
func ParseSwitch(h http.Header) Switch {
	sw := Switch{Enabled: h.Get("X-SysPrompt") != "0", off: map[string]bool{}}
	if raw := h.Get("X-SysPrompt-Off"); raw != "" {
		for _, scene := range splitComma(raw) {
			sw.off[scene] = true
		}
	}
	return sw
}

// IsOff 判断某场景是否被局部关闭。
func (sw Switch) IsOff(scene string) bool { return sw.off[scene] }

// OffScenes 返回被局部关闭的场景列表，用于审计。
func (sw Switch) OffScenes() []string {
	out := make([]string, 0, len(sw.off))
	for k := range sw.off {
		out = append(out, k)
	}
	return out
}

func splitComma(raw string) []string {
	var out []string
	start := 0
	for i := 0; i <= len(raw); i++ {
		if i == len(raw) || raw[i] == ',' {
			part := raw[start:i]
			for len(part) > 0 && part[0] == ' ' {
				part = part[1:]
			}
			for len(part) > 0 && part[len(part)-1] == ' ' {
				part = part[:len(part)-1]
			}
			if part != "" {
				out = append(out, part)
			}
			start = i + 1
		}
	}
	return out
}
