package tui

import (
	"fmt"
	"net/url"
	"strings"
)

// load 按当前分区刷新列表；失败时保留状态栏错误，不清空已有数据。
func (m *model) load() error {
	sec := sections[m.section]
	path := sec.path
	switch sec.id {
	case "rooms", "memory":
		path += "?project_id=" + url.QueryEscape(m.project)
	case "git":
		path += "?folder=" + url.QueryEscape(m.project) + "&limit=100"
	}
	data, err := m.fetch(path)
	if err != nil {
		return err
	}
	switch sec.id {
	case "overview":
		m.rows = overviewRows(data)
	case "git":
		m.rows = genericRows(asMap(data["history"]), "git")
	case "prompts":
		m.rows = systemPromptRows(data)
		m.systemBody = text(data["body"])
	default:
		m.rows = genericRows(data, sec.id)
	}
	if m.filter != "" {
		m.rows = applyFilter(m.rows, m.filter)
	}
	m.touch(fmt.Sprintf("%s · %d 项", sec.label, len(m.rows)))
	return nil
}

// overviewRows 把总览转成一行 KPI 加各项目卡。
func overviewRows(data map[string]any) []row {
	totals := asMap(data["totals"])
	rows := []row{{
		title: "总览 KPI",
		sub: fmt.Sprintf("项目 %s · 房间 %s · 会话 %s · 消息 %s · Key %s",
			text(totals["projects"]), text(totals["rooms"]), text(totals["sessions"]),
			text(totals["messages"]), text(totals["keys"])),
		data: totals,
	}}
	for _, item := range objects(data["items"]) {
		rows = append(rows, row{
			title: text(item["folder"]) + " · " + text(item["name"]),
			sub: fmt.Sprintf("房间 %s · 会话 %s · 消息 %s · Key %s · 更新 %s",
				text(item["rooms"]), text(item["sessions"]), text(item["messages"]),
				text(item["keys"]), shortTime(text(item["last_at"]))),
			data: item,
		})
	}
	return rows
}

// genericRows 把通用 items 数组转成行；不同分区用各自的标题格式。
func genericRows(data map[string]any, sec string) []row {
	items := objects(data["items"])
	rows := make([]row, 0, len(items))
	for _, item := range items {
		rows = append(rows, rowFor(sec, item))
	}
	return rows
}

func applyFilter(rows []row, needle string) []row {
	needle = strings.ToLower(needle)
	out := make([]row, 0, len(rows))
	for _, r := range rows {
		if strings.Contains(strings.ToLower(r.title+r.sub), needle) {
			out = append(out, r)
		}
	}
	return out
}

// objects 把任意 JSON 数组转成对象列表。
func objects(v any) []map[string]any {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(list))
	for _, item := range list {
		if m, ok := item.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// asMap 把任意 JSON 对象转成 map，失败时返回空 map。
func asMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

// text 把 JSON 标量转成可读字符串。
func text(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		if x {
			return "是"
		}
		return "否"
	case float64:
		return fmt.Sprintf("%.0f", x)
	default:
		return fmt.Sprint(x)
	}
}

// joinAny 把 JSON 数组拼成逗号串。
func joinAny(v any) string {
	list, ok := v.([]any)
	if !ok || len(list) == 0 {
		return "—"
	}
	parts := make([]string, 0, len(list))
	for _, item := range list {
		parts = append(parts, text(item))
	}
	return strings.Join(parts, ",")
}
