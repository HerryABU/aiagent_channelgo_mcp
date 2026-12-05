// Package tui 提供 channelgo 的全屏文本界面：分区导航、列表、详情与命令模式。
package tui

import (
	"aiagent_channelgo_mcp/internal/cli"
	"encoding/json"
	"fmt"
	"time"
)

// section 是一个顶层分区；path 是默认取数接口。
type section struct {
	id    string
	label string
	path  string
}

// sections 是 TUI 左侧固定的分区清单，顺序即键盘 Tab 的循环顺序。
var sections = []section{
	{id: "overview", label: "概览", path: "/v1/admin/overview"},
	{id: "projects", label: "项目", path: "/v1/admin/projects"},
	{id: "rooms", label: "房间", path: "/v1/admin/rooms"},
	{id: "keys", label: "Key", path: "/v1/admin/keys"},
	{id: "agents", label: "Agent", path: "/v1/admin/agents"},
	{id: "logs", label: "日志", path: "/v1/admin/logs?limit=200"},
	{id: "audit", label: "审计", path: "/v1/admin/audit?limit=200"},
	{id: "memory", label: "记忆", path: "/v1/admin/memory"},
	{id: "git", label: "Git", path: "/v1/admin/git/commits"},
	{id: "prompts", label: "提示词", path: "/v1/admin/system-prompt"},
}

// row 是中间列表的一行，data 保存原始 JSON 供右侧详情展示。
type row struct {
	title string
	sub   string
	data  map[string]any
}

// model 持有 TUI 的全部可变状态；所有更新都在 UI 线程内通过 QueueUpdateDraw 完成。
type model struct {
	base       string
	client     *cli.Client
	section    int
	project    string
	filter     string
	inputMode  string
	editorMode bool
	systemBody string
	rows       []row
	cursor     map[string]int
	detail     map[string]any
	status     string
	updatedAt  string
}

// isPrompts 判断当前是否落在可编辑的提示词分区。
func (m *model) isPrompts() bool {
	return m.section >= 0 && m.section < len(sections) && sections[m.section].id == "prompts"
}

// newModel 初始化状态，默认落在概览分区、默认项目。
func newModel(base, token string) *model {
	c := cli.New(base)
	c.Token = token
	return &model{
		base: base, client: c, project: "default",
		cursor: map[string]int{}, updatedAt: "—",
		status: "就绪",
	}
}

// fetch 调用管理 API 并返回 data 对象；错误信息直接写入状态栏。
func (m *model) fetch(path string) (map[string]any, error) {
	data, err := m.client.Call("GET", path, nil)
	if err != nil {
		m.status = "加载失败 " + path + ": " + err.Error()
		return nil, err
	}
	return data, nil
}

// setSection 切换分区：记住旧分区光标，恢复新分区光标并清空过滤。
func (m *model) setSection(index int) {
	if index < 0 || index >= len(sections) {
		return
	}
	m.section = index
	m.filter = ""
	if _, ok := m.cursor[sections[index].id]; !ok {
		m.cursor[sections[index].id] = 0
	}
}

// pick 记住当前行并刷新详情面板。
func (m *model) pick(index int, detail func(string)) {
	if index < 0 || index >= len(m.rows) {
		detail("")
		return
	}
	m.cursor[sections[m.section].id] = index
	m.detail = m.rows[index].data
	detail(m.detailText())
}

// detailText 把当前行格式化为带标题的 JSON 文本。
func (m *model) detailText() string {
	if m.detail == nil {
		return "[green]channelgo 全屏文本界面[-]\n\n分区: " + sections[m.section].label +
			"\n项目: " + m.project + "\n过滤: " + m.filter +
			"\n\ne 编辑提示词（提示词分区）  Tab 切面板  h/l 切分区  j/k 移动  ↵ 详情  / 过滤  : 命令  r 刷新  q 退出"
	}
	b, _ := json.MarshalIndent(m.detail, "", "  ")
	return "[green]选中详情[-]\n" + string(b)
}

// touch 更新状态栏的时间戳。
func (m *model) touch(message string) {
	m.status = message
	m.updatedAt = time.Now().Format("15:04:05")
}

// errText 把错误转成一行可读状态。
func errText(what string, err error) string {
	return fmt.Sprintf("%s失败: %v", what, err)
}
