package catalog

import (
	"strings"
	"testing"
)

func TestSystemPromptDefaultSaveReset(t *testing.T) {
	s, path := newStore(t)
	body, saved := s.SystemPromptText()
	if saved || body == "" {
		t.Fatal("默认应返回内置系统提示词且未自定义")
	}
	if !strings.Contains(body, "/v1/hello") || !strings.Contains(body, "session_id") {
		t.Fatal("内置系统提示词应说明握手接口与房间概念")
	}
	if _, err := s.SaveSystemPrompt("自定义说明"); err != nil {
		t.Fatalf("保存: %v", err)
	}
	body, saved = s.SystemPromptText()
	if !saved || body != "自定义说明" {
		t.Fatalf("保存后应返回自定义正文: %q saved=%v", body, saved)
	}
	// 重新载入应持久化。
	s2, err := New(path)
	if err != nil {
		t.Fatalf("重新载入: %v", err)
	}
	body, saved = s2.SystemPromptText()
	if !saved || body != "自定义说明" {
		t.Fatalf("持久化失败: %q saved=%v", body, saved)
	}
	if err := s2.ResetSystemPrompt(); err != nil {
		t.Fatalf("重置: %v", err)
	}
	body, saved = s2.SystemPromptText()
	if saved || !strings.Contains(body, "/v1/hello") {
		t.Fatal("重置后应回到内置说明")
	}
}

func TestSystemPromptRejectsEmpty(t *testing.T) {
	s, _ := newStore(t)
	if _, err := s.SaveSystemPrompt("   "); err == nil {
		t.Fatal("空正文应被拒绝")
	}
}

func TestDefaultSystemPromptUsesKnownVars(t *testing.T) {
	known := map[string]bool{}
	for _, v := range Variables() {
		known[v.Name] = true
	}
	body := DefaultSystemPrompt()
	for _, part := range strings.Split(body, "{{")[1:] {
		end := strings.Index(part, "}}")
		if end < 0 {
			t.Fatalf("占位符未闭合: %q", part)
		}
		if !known[part[:end]] {
			t.Fatalf("系统提示词使用了未声明变量 %q", part[:end])
		}
	}
}
