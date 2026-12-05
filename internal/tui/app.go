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

// wireKeys 注册全局按键：/ 过滤、: 命令、Tab 切分区、r 刷新、q 退出。
func wireKeys(b *bound, m *model) {
	app, ui := b.app, b.ui
	app.SetInputCapture(func(ev *tcell.EventKey) *tcell.EventKey {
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
		}
		switch ev.Key() {
		case tcell.KeyCtrlC:
			app.Stop()
			return nil
		case tcell.KeyTab, tcell.KeyBacktab:
			delta := 1
			if ev.Key() == tcell.KeyBacktab {
				delta = -1
			}
			ui.nav.SetCurrentItem((m.section + delta + len(sections)) % len(sections))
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

// beginInput 进入命令或过滤输入模式。
func beginInput(b *bound, m *model, mode string) {
	m.inputMode = mode
	label := ": "
	if mode == "filter" {
		label = "/ "
	}
	b.ui.input.SetLabel(label).SetText("")
	b.ui.key.SetText(keyText(m))
	b.app.SetFocus(b.ui.input)
}

// inputDone 处理输入框的确认或取消，并把焦点还给分区列表。
func inputDone(b *bound, m *model, key tcell.Key) {
	text := b.ui.input.GetText()
	mode := m.inputMode
	m.inputMode = ""
	b.ui.input.SetLabel(": ").SetText("")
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
