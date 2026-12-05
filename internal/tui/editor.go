package tui

import (
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// editor 承载系统提示词的可编辑界面；与浏览界面通过 SetRoot 切换。
type editor struct {
	area   *tview.TextArea
	head   *tview.TextView
	root   tview.Primitive
	main   tview.Primitive
	onSave func(string) error
	onDone func()
}

// newEditor 构造编辑覆盖层：多行编辑区 + 顶部状态条 + 底部键位条。
// onSave 返回错误时留在编辑模式，由调用方把错误写入状态。
func newEditor(main tview.Primitive, body string, onSave func(string) error, onDone func()) *editor {
	area := tview.NewTextArea().SetText(body, true)
	area.SetBorder(true).SetTitle(" 系统提示词（软件用法）· Ctrl+S 保存 · Esc 取消 ")
	area.SetBorderColor(tcell.ColorYellow)

	head := tview.NewTextView().SetDynamicColors(true)
	head.SetText(" [yellow]编辑模式[-]  修改后 Ctrl+S 保存并下发，Esc 放弃修改")

	root := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(head, 1, 0, false).
		AddItem(area, 0, 1, true)

	return &editor{area: area, head: head, root: root, main: main, onSave: onSave, onDone: onDone}
}

// handleKey 在编辑模式下处理全局按键；返回 true 表示事件已消费。
// Ctrl+S 保存，Esc 取消，其余按键交给 TextArea 正常输入。
func (e *editor) handleKey(ev *tcell.EventKey) bool {
	switch ev.Key() {
	case tcell.KeyCtrlS:
		if err := e.onSave(e.area.GetText()); err != nil {
			e.headMessage("保存失败: " + err.Error())
			return true
		}
		e.onDone()
		return true
	case tcell.KeyEscape:
		e.onDone()
		return true
	}
	return false
}

// headMessage 把一行提示写到编辑区顶部状态条。
func (e *editor) headMessage(text string) {
	e.head.SetText(" [red]" + text + "[-]  Ctrl+S 重试 · Esc 放弃")
}

// open 切换到编辑覆盖层并把焦点放到多行编辑区。
func (e *editor) open(app *tview.Application) {
	app.SetRoot(e.root, true).SetFocus(e.area)
}

// close 退出编辑覆盖层，回到主界面。
func (e *editor) close(app *tview.Application, focus tview.Primitive) {
	app.SetRoot(e.main, true).SetFocus(focus)
}

// openPromptEditor 打开系统提示词的多行编辑器；正文取当前分区已加载内容。
func openPromptEditor(b *bound, m *model) {
	if !m.isPrompts() {
		return
	}
	done := func() {
		m.editorMode = false
		if b.editor != nil {
			b.editor.close(b.app, b.ui.list)
			b.editor = nil
		}
		_ = m.load()
		b.refresh()
		m.touch("已退出编辑")
		b.ui.top.SetText(topText(m))
	}
	save := func(body string) error {
		if _, err := m.client.Call("POST", "/v1/admin/system-prompt/save", map[string]any{
			"body": body, "confirm": true,
		}); err != nil {
			return err
		}
		m.touch("系统提示词已保存")
		return nil
	}
	m.editorMode = true
	b.editor = newEditor(b.main, m.systemBody, save, done)
	b.editor.open(b.app)
}
