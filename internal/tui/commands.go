package tui

import "strings"

// actions 把 UI 操作注入命令层，避免命令层依赖 tview 控件。
type actions struct {
	refresh    func()
	quit       func()
	showDetail func(string)
	section    func(int)
	edit       func() // 打开系统提示词编辑器
}

// runCommand 解析并执行一条冒号命令，返回要显示在状态栏的消息。
func runCommand(m *model, line string, a actions) string {
	parts := strings.Fields(strings.TrimSpace(line))
	if len(parts) == 0 {
		return ""
	}
	name := strings.ToLower(strings.TrimPrefix(parts[0], ":"))
	args := parts[1:]
	switch name {
	case "q", "quit", "exit":
		a.quit()
		return "退出"
	case "h", "help", "?":
		a.showDetail(helpText())
		return "帮助已显示在右侧"
	case "r", "refresh":
		a.refresh()
		return "已刷新"
	case "web":
		a.showDetail("[green]Web UI[-]\n" + m.base + "/\n日志窗口: " + m.base + "/logs")
		return "Web 地址已显示在右侧"
	case "p", "project":
		if len(args) == 0 {
			return "用法: :project <文件夹>"
		}
		m.project = args[0]
		m.cursor = map[string]int{}
		a.refresh()
		return "项目 → " + m.project
	case "f", "filter":
		m.filter = strings.Join(args, " ")
		a.refresh()
		return "过滤 → " + m.filter
	case "c", "clear":
		m.filter = ""
		a.refresh()
		return "已清空过滤"
	case "prompt", "sysprompt":
		if a.edit == nil {
			return "当前入口不支持编辑提示词"
		}
		a.edit()
		return "已打开系统提示词编辑器"
	default:
		for i, sec := range sections {
			if sec.id == name || sec.label == parts[0] {
				a.section(i)
				return "分区 → " + sec.label
			}
		}
		return "未知命令: " + name + "（:help 查看）"
	}
}

// helpText 返回右侧详情面板显示的帮助正文。
func helpText() string {
	return `[green]命令模式（按 : 打开）[-]
:help            显示本帮助
:refresh         立即刷新当前分区
:overview        跳到概览（也可用 :项目 / :rooms 等）
:project <folder> 切换项目上下文
:filter <text>   过滤当前列表
:clear           清空过滤
:prompt          编辑系统提示词（也可用提示词分区按 e）
:web             显示 Web UI 与日志窗口地址
:quit            退出 TUI

[green]键位[-]
Tab/Shift+Tab 横向轮转面板：分区 → 列表 → 详情 → 输入
h/l 或 ←/→   切换分区（1-9 直接跳到第 N 个分区）
j/k 或 ↑/↓   移动光标
↵            查看选中项详情（再次按 :help 可回到帮助）
e            编辑系统提示词（提示词分区、列表聚焦时）
/            过滤当前列表
:            命令模式
r            刷新
Esc          取消输入或清空过滤
q / Ctrl+C   退出`
}
