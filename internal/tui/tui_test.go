package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func TestGenericRowsGit(t *testing.T) {
	data := map[string]any{"history": map[string]any{
		"items": []any{map[string]any{
			"hash": "abcdef1234567890", "short": "abcdef1", "subject": "feat: 测试提交",
			"when": "2026-12-05T08:00:00Z", "added": 3, "deleted": 1, "file_count": 2,
		}},
	}}
	rows := genericRows(asMap(data["history"]), "git")
	if len(rows) != 1 {
		t.Fatalf("want 1 row, got %d", len(rows))
	}
	if !strings.Contains(rows[0].title, "abcdef1") || !strings.Contains(rows[0].title, "测试提交") {
		t.Fatalf("title mismatch: %q", rows[0].title)
	}
	if !strings.Contains(rows[0].sub, "+3/-1") || !strings.Contains(rows[0].sub, "2 文件") {
		t.Fatalf("sub mismatch: %q", rows[0].sub)
	}
}

func TestOverviewRows(t *testing.T) {
	data := map[string]any{
		"totals": map[string]any{"projects": 1.0, "rooms": 2.0, "messages": 7.0},
		"items":  []any{map[string]any{"folder": "default", "name": "示例", "rooms": 2.0}},
	}
	rows := overviewRows(data)
	if len(rows) != 2 {
		t.Fatalf("want 2 rows, got %d", len(rows))
	}
	if !strings.Contains(rows[0].sub, "消息 7") || !strings.Contains(rows[1].title, "示例") {
		t.Fatalf("unexpected rows: %+v", rows)
	}
}

func TestApplyFilter(t *testing.T) {
	rows := []row{{title: "Alpha", sub: "one"}, {title: "Beta", sub: "two"}}
	got := applyFilter(rows, "alp")
	if len(got) != 1 || got[0].title != "Alpha" {
		t.Fatalf("filter failed: %+v", got)
	}
}

func TestRunCommand(t *testing.T) {
	m := newModel("http://127.0.0.1:18080", "token")
	var section, refreshes int
	var detail string
	msg := runCommand(m, ":project demo", actions{
		refresh:    func() { refreshes++ },
		quit:       func() {},
		showDetail: func(s string) { detail = s },
		section:    func(int) { section++ },
	})
	if m.project != "demo" || refreshes != 1 || !strings.Contains(msg, "demo") {
		t.Fatalf("project command failed: project=%q refreshes=%d msg=%q", m.project, refreshes, msg)
	}
	if out := runCommand(m, ":help", actions{showDetail: func(s string) { detail = s },
		refresh: func() {}, quit: func() {}, section: func(int) {}}); !strings.Contains(out, "帮助") || detail == "" {
		t.Fatalf("help command failed: out=%q detail=%q", out, detail)
	}
	runCommand(m, ":rooms", actions{refresh: func() {}, quit: func() {}, section: func(int) { section++ },
		showDetail: func(string) {}})
	if section != 1 {
		t.Fatalf("section command failed: %d", section)
	}
}

func TestLayoutRenders(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	m := newModel("http://127.0.0.1:18080", "token")
	m.rows = []row{{title: "测试行", sub: "摘要", data: map[string]any{"id": "x"}}}
	b := newApp(m, screen)
	b.refresh()

	done := make(chan error, 1)
	go func() { done <- b.app.Run() }()
	defer func() {
		b.app.Stop()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("app 未在 2 秒内退出")
		}
	}()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		cells, _, _ := screen.GetContents()
		var sb strings.Builder
		for _, cell := range cells {
			sb.WriteString(string(cell.Runes))
		}
		frame := sb.String()
		if strings.Contains(frame, "channelgo TUI") && strings.Contains(frame, "测试行") &&
			strings.Contains(frame, "分区") && strings.Contains(frame, "详情") {
			return
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatal("模拟屏幕上未渲染出四区布局")
}

func TestKeyNavigation(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	m := newModel("http://127.0.0.1:18080", "token")
	b := newApp(m, screen)
	b.refresh()
	done := make(chan error, 1)
	go func() { done <- b.app.Run() }()
	defer func() {
		b.app.Stop()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("app 未在 2 秒内退出")
		}
	}()

	time.Sleep(80 * time.Millisecond)
	// Tab 横向轮转焦点：nav → list → detail → input → nav。
	for i, want := range []string{"list", "detail", "input", "nav"} {
		screen.InjectKey(tcell.KeyTab, 0, tcell.ModNone)
		time.Sleep(60 * time.Millisecond)
		got := make(chan tview.Primitive, 1)
		b.app.QueueUpdateDraw(func() { got <- b.app.GetFocus() })
		select {
		case focus := <-got:
			if focus != b.focusWidget(want) {
				t.Fatalf("第 %d 次 Tab 应聚焦 %s，实际 %T", i+1, want, focus)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("Tab 事件未被处理")
		}
	}
	// 焦点回到 nav 后，h 切到上一个分区（当前 0 → 循环到最后一个）。
	screen.InjectKey(tcell.KeyRune, 'h', tcell.ModNone)
	time.Sleep(60 * time.Millisecond)
	section := make(chan int, 1)
	b.app.QueueUpdateDraw(func() { section <- m.section })
	select {
	case got := <-section:
		if got != len(sections)-1 {
			t.Fatalf("h 未切到上一分区: %d", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("h 事件未被处理")
	}
	// Shift+Tab 反向轮转：nav → input。
	screen.InjectKey(tcell.KeyBacktab, 0, tcell.ModNone)
	time.Sleep(60 * time.Millisecond)
	back := make(chan tview.Primitive, 1)
	b.app.QueueUpdateDraw(func() { back <- b.app.GetFocus() })
	select {
	case focus := <-back:
		if focus != b.ui.input {
			t.Fatalf("Shift+Tab 应回到输入框，实际 %T", focus)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Backtab 事件未被处理")
	}

	// Esc 退出输入模式，焦点回 nav，再测 : 命令模式。
	screen.InjectKey(tcell.KeyEscape, 0, tcell.ModNone)
	time.Sleep(60 * time.Millisecond)
	screen.InjectKey(tcell.KeyRune, ':', tcell.ModNone)
	time.Sleep(80 * time.Millisecond)
	mode := make(chan string, 1)
	b.app.QueueUpdateDraw(func() { mode <- m.inputMode })
	select {
	case got := <-mode:
		if got != "command" {
			t.Fatalf(": 未进入命令模式: %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal(": 事件未被处理")
	}
}
