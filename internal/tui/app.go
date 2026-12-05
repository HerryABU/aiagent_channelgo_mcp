package tui

import (
	"aiagent_channelgo_mcp/internal/cli"
	"os"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// views 收集需要跨回调访问的控件。
type views struct {
	top    *tview.TextView
	nav    *tview.List
	list   *tview.List
	detail *tview.TextView
	key    *tview.TextView
	input  *tview.InputField
}

// bound 把应用、控件与刷新闭包绑在一起。
type bound struct {
	app     *tview.Application
	ui      *views
	refresh func()
	focus   int             // 当前焦点在 focusOrder 中的索引
	main    tview.Primitive // 浏览界面的根布局，编辑模式切换用
	editor  *editor         // 当前打开的编辑器，nil 表示不在编辑模式
}

// focusOrder 是 Tab 横向轮转的面板顺序：分区 → 列表 → 详情 → 输入。
var focusOrder = []string{"nav", "list", "detail", "input"}

// focusWidget 按名称取控件；供 Tab 焦点轮转复用。
func (b *bound) focusWidget(name string) tview.Primitive {
	switch name {
	case "nav":
		return b.ui.nav
	case "list":
		return b.ui.list
	case "detail":
		return b.ui.detail
	case "input":
		return b.ui.input
	}
	return b.ui.nav
}

// Run 在真实终端进入全屏界面；非 TTY（管道、CI）回退到行式 TUI。
func Run(base, token string) error {
	if !isTerminal() {
		return cli.TUI(base, token, os.Stdin, os.Stdout)
	}
	return runFull(base, token, nil)
}

// runFull 构建并运行全屏界面；screen 非 nil 时用于单测的模拟屏幕。
func runFull(base, token string, screen tcell.Screen) error {
	m := newModel(base, token)
	b := newApp(m, screen)
	if err := m.load(); err != nil {
		m.status = errText("加载", err)
	}
	b.refresh()
	if screen != nil {
		if err := screen.Init(); err != nil {
			return err
		}
	}
	stop := make(chan struct{})
	defer close(stop)
	go autoRefresh(b, m, stop)
	return b.app.Run()
}

func newApp(m *model, screen tcell.Screen) *bound {
	ui := &views{
		top:    tview.NewTextView().SetDynamicColors(true),
		nav:    buildNav(m, func(int) {}),
		list:   tview.NewList(),
		detail: buildDetail(),
		key:    tview.NewTextView().SetDynamicColors(true),
		input:  tview.NewInputField().SetLabel(": "),
	}
	app := tview.NewApplication()
	if screen != nil {
		app.SetScreen(screen)
	}
	b := &bound{app: app, ui: ui}
	b.refresh = func() { refresh(b, m) }
	ui.input.SetDoneFunc(func(key tcell.Key) { inputDone(b, m, key) })
	wireNav(b, m)
	wireList(b, m)
	wireKeys(b, m)
	middle := tview.NewFlex().
		AddItem(ui.nav, 22, 0, true).
		AddItem(ui.list, 0, 1, true).
		AddItem(ui.detail, 0, 1, false)
	root := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(ui.top, 1, 0, false).
		AddItem(middle, 0, 1, true).
		AddItem(ui.key, 1, 0, false).
		AddItem(ui.input, 1, 0, false)
	app.SetRoot(root, true).SetFocus(ui.nav)
	b.main = root
	b.focus = 0
	return b
}

// detailSetter 返回写详情面板的闭包，供各回调复用。
func detailSetter(b *bound) func(string) {
	return func(s string) { b.ui.detail.SetText(s) }
}

// refresh 重新取数并重建列表，保留当前分区的光标位置。
func refresh(b *bound, m *model) {
	ui := b.ui
	if err := m.load(); err != nil {
		m.status = errText("加载", err)
	}
	m.detail = nil
	ui.list.Clear()
	ui.list.SetTitle(" " + sections[m.section].label + " ")
	for _, r := range m.rows {
		ui.list.AddItem(r.title, r.sub, 0, nil)
	}
	idx := m.cursor[sections[m.section].id]
	if idx >= len(m.rows) {
		idx = 0
	}
	ui.list.SetCurrentItem(idx)
	m.pick(idx, detailSetter(b))
	ui.top.SetText(topText(m))
	ui.key.SetText(keyText(m))
}

// wireNav 让分区切换触发重新取数。
func wireNav(b *bound, m *model) {
	b.ui.nav.SetChangedFunc(func(index int, _, _ string, _ rune) {
		if index < 0 || index >= len(sections) || index == m.section {
			return
		}
		m.setSection(index)
		b.refresh()
	})
	b.ui.nav.SetSelectedFunc(func(index int, _, _ string, _ rune) {
		if index >= 0 && index < len(sections) {
			m.setSection(index)
			b.refresh()
		}
	})
}

// wireList 让光标移动把原始 JSON 显示到右侧。
func wireList(b *bound, m *model) {
	b.ui.list.SetChangedFunc(func(index int, _, _ string, _ rune) {
		m.pick(index, detailSetter(b))
	})
	b.ui.list.SetSelectedFunc(func(index int, _, _ string, _ rune) {
		m.pick(index, detailSetter(b))
	})
}

// wireKeys 注册全局按键：Tab 横向轮转面板、h/l 与数字键切分区、/ 过滤、: 命令、r 刷新、q 退出。
func wireKeys(b *bound, m *model) {
	app, ui := b.app, b.ui
	app.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
		// 编辑模式优先：Ctrl+S 保存、Esc 取消，其余按键交给 TextArea。
		if b.editor != nil {
			if b.editor.handleKey(ev) {
				return nil
			}
			return ev
		}
		// Tab 在所有面板间横向轮转，输入框聚焦时同样生效。
		if ev.Key() == tcell.KeyTab || ev.Key() == tcell.KeyBacktab {
			delta := 1
			if ev.Key() == tcell.KeyBacktab {
				delta = -1
			}
			b.focus = (b.focus + delta + len(focusOrder)) % len(focusOrder)
			app.SetFocus(b.focusWidget(focusOrder[b.focus]))
			return nil
		}
		if app.GetFocus() == ui.input {
			if ev.Key() == tcell.KeyEscape {
				ui.input.SetText("")
			}
			return ev
		}
		switch ev.Rune() {
		case ':':
			beginInput(b, m, "command")
			return nil
		case '/':
			beginInput(b, m, "filter")
			return nil
		case 'q':
			app.Stop()
			return nil
		case 'r':
			b.refresh()
			return nil
		case 'h':
			selectSection(b, m, m.section-1)
			return nil
		case 'l':
			selectSection(b, m, m.section+1)
			return nil
		case 'e':
			// 提示词分区下按 e 进入系统提示词编辑。
			if m.isPrompts() && app.GetFocus() == ui.list {
				openPromptEditor(b, m)
				return nil
			}
		}
		if ev.Rune() >= '1' && ev.Rune() <= '9' {
			idx := int(ev.Rune() - '1')
			if idx < len(sections) {
				selectSection(b, m, idx)
			}
			return nil
		}
		switch ev.Key() {
		case tcell.KeyCtrlC:
			app.Stop()
			return nil
		case tcell.KeyLeft:
			selectSection(b, m, m.section-1)
			return nil
		case tcell.KeyRight:
			selectSection(b, m, m.section+1)
			return nil
		case tcell.KeyEscape:
			if m.filter != "" {
				m.filter = ""
				b.refresh()
			}
			return nil
		}
		return ev
	})
}

// selectSection 切换分区：导航的 ChangedFunc 会完成取数与详情刷新。
func selectSection(b *bound, m *model, index int) {
	idx := (index + len(sections)) % len(sections)
	b.ui.nav.SetCurrentItem(idx)
}

// beginInput 进入命令或过滤输入模式。
func beginInput(b *bound, m *model, mode string) {
	m.inputMode = mode
	label := ": "
	if mode == "filter" {
		label = "/ "
	}
	b.ui.input.SetLabel(label).SetText("")
	b.ui.key.SetText(keyText(m))
	b.focus = 3
	b.app.SetFocus(b.ui.input)
}

// inputDone 处理输入框的确认或取消，并把焦点还给分区列表。
func inputDone(b *bound, m *model, key tcell.Key) {
	text := b.ui.input.GetText()
	mode := m.inputMode
	m.inputMode = ""
	b.ui.input.SetLabel(": ").SetText("")
	b.focus = 0
	b.app.SetFocus(b.ui.nav)
	if key == tcell.KeyEscape {
		b.ui.key.SetText(keyText(m))
		b.ui.top.SetText(topText(m))
		return
	}
	if mode == "filter" {
		m.filter = text
		b.refresh()
		m.touch("过滤 → " + valueOr(text, "无"))
	} else if mode == "command" {
		m.touch(runCommand(m, text, actions{
			refresh: b.refresh, quit: b.app.Stop,
			showDetail: detailSetter(b),
			edit:       func() { openPromptEditor(b, m) },
			section: func(index int) {
				b.ui.nav.SetCurrentItem(index)
				m.setSection(index)
				b.refresh()
			},
		}))
	}
	b.ui.key.SetText(keyText(m))
	b.ui.top.SetText(topText(m))
}
