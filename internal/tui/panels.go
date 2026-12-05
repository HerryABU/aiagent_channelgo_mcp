package tui

import (
	"fmt"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// topText 生成顶部状态条：服务地址、分区、项目、过滤、状态与更新时间。
func topText(m *model) string {
	return fmt.Sprintf(" [white::b]channelgo TUI[-]  %s  [cyan]%s[-]  项目 [yellow]%s[-]  过滤 %s  %s  更新 %s",
		m.base, sections[m.section].label, m.project,
		valueOr(m.filter, "无"), m.status, m.updatedAt)
}

// keyText 生成底部常驻键位条。
func keyText(m *model) string {
	if m.editorMode {
		return " [yellow]编辑模式[-]  Ctrl+S 保存  Esc 取消  （其余按键写入编辑区）"
	}
	if m.inputMode != "" {
		return " [yellow]输入模式[-]  Enter 执行  Esc 取消  （其余按键写入输入框）"
	}
	base := " [green]Tab[-] 切面板  [green]h/l[-] 或 [green]1-9[-] 切分区  [green]j/k[-] 移动  [green]↵[-] 详情  [green]/[-] 过滤  [green]:[-] 命令  [green]r[-] 刷新  [green]q[-] 退出"
	if m.isPrompts() {
		return " [green]e[-] 编辑系统提示词  " + base
	}
	return base
}

// buildNav 构建左侧分区列表，选中即切换分区。
func buildNav(m *model, onPick func(int)) *tview.List {
	list := tview.NewList()
	list.SetBorder(true).SetTitle(" 分区 ")
	list.SetBorderColor(tcell.ColorSteelBlue)
	list.ShowSecondaryText(false)
	for _, sec := range sections {
		list.AddItem(sec.label, "", 0, nil)
	}
	list.SetCurrentItem(m.section)
	list.SetChangedFunc(func(index int, _, _ string, _ rune) {
		if index >= 0 && index < len(sections) {
			onPick(index)
		}
	})
	list.SetSelectedFunc(func(index int, _, _ string, _ rune) { onPick(index) })
	return list
}

// buildList 构建中间数据列表，光标移动即刷新右侧详情。
func buildList(m *model, onPick func(int)) *tview.List {
	list := tview.NewList()
	list.SetBorder(true).SetTitle(" " + sections[m.section].label + " ")
	list.SetBorderColor(tcell.ColorSteelBlue)
	list.ShowSecondaryText(true)
	for _, r := range m.rows {
		list.AddItem(r.title, r.sub, 0, nil)
	}
	idx := m.cursor[sections[m.section].id]
	if idx >= len(m.rows) {
		idx = 0
	}
	list.SetCurrentItem(idx)
	list.SetChangedFunc(func(index int, _, _ string, _ rune) { onPick(index) })
	list.SetSelectedFunc(func(index int, _, _ string, _ rune) { onPick(index) })
	return list
}

// buildDetail 构建右侧详情面板。
func buildDetail() *tview.TextView {
	view := tview.NewTextView().SetDynamicColors(true).SetWordWrap(true).SetScrollable(true)
	view.SetBorder(true).SetTitle(" 详情 ")
	view.SetBorderColor(tcell.ColorSteelBlue)
	return view
}

// valueOr 在值为空时返回占位文本。
func valueOr(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}
