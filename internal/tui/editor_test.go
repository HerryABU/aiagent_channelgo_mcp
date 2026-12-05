package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func TestSystemPromptRows(t *testing.T) {
	data := map[string]any{
		"id": "system", "saved": true, "body": strings.Repeat("说", 100),
	}
	rows := systemPromptRows(data)
	if len(rows) != 1 {
		t.Fatalf("want 1 row, got %d", len(rows))
	}
	if !strings.Contains(rows[0].title, "自定义") || !strings.Contains(rows[0].sub, "e 编辑") {
		t.Fatalf("unexpected row: %+v", rows[0])
	}
	if !strings.Contains(rows[0].sub, "100") {
		t.Fatalf("字数未显示: %q", rows[0].sub)
	}
}

func TestEditorHandleKey(t *testing.T) {
	var saved string
	var done int
	e := newEditor(tview.NewTextView(), "初始正文", func(body string) error {
		saved = body
		return nil
	}, func() { done++ })

	// 修改正文后 Ctrl+S 保存。
	e.area.SetText("改过的正文", true)
	if !e.handleKey(tcell.NewEventKey(tcell.KeyCtrlS, 0, tcell.ModNone)) {
		t.Fatal("Ctrl+S 应被编辑模式消费")
	}
	if saved != "改过的正文" || done != 1 {
		t.Fatalf("保存失败: saved=%q done=%d", saved, done)
	}
	// Esc 取消。
	if !e.handleKey(tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone)) {
		t.Fatal("Esc 应被编辑模式消费")
	}
	if done != 2 {
		t.Fatalf("Esc 应触发 done, got %d", done)
	}
	// 普通按键不消费，交给 TextArea。
	if e.handleKey(tcell.NewEventKey(tcell.KeyRune, 'a', tcell.ModNone)) {
		t.Fatal("普通字符不应被编辑模式消费")
	}
}

func TestEditorSaveErrorStays(t *testing.T) {
	var done int
	e := newEditor(tview.NewTextView(), "正文", func(string) error {
		return errForTest("保存失败")
	}, func() { done++ })
	if !e.handleKey(tcell.NewEventKey(tcell.KeyCtrlS, 0, tcell.ModNone)) {
		t.Fatal("Ctrl+S 应被消费")
	}
	if done != 0 {
		t.Fatal("保存失败时不应退出编辑模式")
	}
}

type errForTest string

func (e errForTest) Error() string { return string(e) }

func TestEnterEditorOnE(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	m := newModel("http://127.0.0.1:18080", "token")
	// 切到提示词分区，加载一行数据。
	for i, sec := range sections {
		if sec.id == "prompts" {
			m.setSection(i)
			break
		}
	}
	if !m.isPrompts() {
		t.Fatal("未能切到提示词分区")
	}
	m.rows = systemPromptRows(map[string]any{"id": "system", "saved": false, "body": "正文"})
	m.systemBody = "正文"
	b := newApp(m, screen)
	b.refresh()
	done := make(chan error, 1)
	go func() { done <- b.app.Run() }()
	defer func() {
		b.app.Stop()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("app 未退出")
		}
	}()

	time.Sleep(80 * time.Millisecond)
	// 聚焦到列表（Tab 一次），按 e 进入编辑。
	screen.InjectKey(tcell.KeyTab, 0, tcell.ModNone)
	time.Sleep(60 * time.Millisecond)
	screen.InjectKey(tcell.KeyRune, 'e', tcell.ModNone)
	time.Sleep(80 * time.Millisecond)
	got := make(chan bool, 1)
	b.app.QueueUpdateDraw(func() { got <- m.editorMode && b.editor != nil })
	select {
	case inEditor := <-got:
		if !inEditor {
			t.Fatal("按 e 后应进入编辑模式")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("e 事件未被处理")
	}
	// Esc 取消编辑，应回到浏览模式且 b.editor 清空（覆盖 done 回调不 panic）。
	screen.InjectKey(tcell.KeyEscape, 0, tcell.ModNone)
	time.Sleep(80 * time.Millisecond)
	got2 := make(chan bool, 1)
	b.app.QueueUpdateDraw(func() { got2 <- m.editorMode || b.editor != nil })
	select {
	case stillEditing := <-got2:
		if stillEditing {
			t.Fatal("Esc 后应退出编辑模式")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Esc 事件未被处理")
	}
}
