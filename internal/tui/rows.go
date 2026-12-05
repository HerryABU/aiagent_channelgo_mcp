package tui

import (
	"fmt"
	"strings"
	"time"
)

// rowFor 按分区生成标题与摘要。
func rowFor(sec string, item map[string]any) row {
	switch sec {
	case "projects":
		return row{title: text(item["folder"]) + " · " + text(item["name"]),
			sub: "别名 " + joinAny(item["aliases"]) + " · 创建 " + shortTime(text(item["created_at"])), data: item}
	case "rooms":
		return row{title: text(item["id"]) + " · " + text(item["name"]),
			sub: fmt.Sprintf("消息 %s · Agent %s · 更新 %s", text(item["count"]),
				joinAny(item["agents"]), shortTime(text(item["last_at"]))), data: item}
	case "keys":
		return row{title: text(item["id"]) + " · " + text(item["agent_name"]),
			sub: fmt.Sprintf("厂商 %s · 状态 %s · 限速 %s/s · 并发 %s",
				text(item["vendor_id"]), text(item["status"]), text(item["rate_per_sec"]),
				text(item["max_concurrent"])), data: item}
	case "agents":
		return row{title: text(item["name"]) + " · " + text(item["vendor"]),
			sub: fmt.Sprintf("Key %s · 暂停 %s · 心跳 %s",
				text(item["key_id"]), text(item["paused"]), shortTime(text(item["last_heartbeat"]))), data: item}
	case "logs":
		return row{title: strings.ToUpper(text(item["level"])) + " · " + text(item["source"]),
			sub: truncate(text(item["message"]), 90) + "  " + shortTime(text(item["at"])), data: item}
	case "audit":
		actor := asMap(item["actor"])
		return row{title: text(item["action"]),
			sub: fmt.Sprintf("%s/%s · %s · %s", text(actor["vendor_id"]), text(actor["agent_name"]),
				text(item["source_ip"]), shortTime(text(item["at"]))), data: item}
	case "memory":
		return row{title: text(item["file"]),
			sub: fmt.Sprintf("事实 %d 条 · 项目 %s", len(objects(item["facts"])), text(item["project_id"])), data: item}
	case "git":
		short := text(item["short"])
		if short == "" {
			short = shortSHA(text(item["hash"]))
		}
		return row{title: short + " " + truncate(text(item["subject"]), 70),
			sub: fmt.Sprintf("%s · +%s/-%s · %s 文件", shortTime(text(item["when"])),
				text(item["added"]), text(item["deleted"]), text(item["file_count"])), data: item}
	default:
		return row{title: truncate(fmt.Sprint(item), 80), sub: sec, data: item}
	}
}

// systemPromptRows 把系统提示词接口数据转成可编辑的一行；按 e 进入多行编辑。
func systemPromptRows(data map[string]any) []row {
	saved := "内置"
	if v, ok := data["saved"].(bool); ok && v {
		saved = "自定义"
	}
	body := text(data["body"])
	preview := body
	if len([]rune(preview)) > 60 {
		preview = truncate(preview, 60) + "…"
	}
	return []row{{
		title: "系统提示词 · " + saved,
		sub:   "软件用法 · 握手时下发 · 共 " + fmt.Sprint(len([]rune(body))) + " 字 · e 编辑",
		data: map[string]any{
			"id": "system", "saved": saved, "chars": len([]rune(body)),
			"preview": preview, "hint": "选中后按 e 编辑，Ctrl+S 保存，Esc 取消",
		},
	}}
}

// applyFilter 对标题与摘要做不区分大小写的子串过滤。

// shortTime 把 RFC3339 时间压成月日时分。
func shortTime(s string) string {
	if len(s) < 16 {
		return "—"
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.Local().Format("01-02 15:04")
	}
	return s[:16]
}

// shortSHA 缩短提交哈希。

// shortSHA 缩短提交哈希。
func shortSHA(s string) string {
	if len(s) > 8 {
		return s[:8]
	}
	return s
}

// truncate 按 rune 截断，避免中文被切一半。

// truncate 按 rune 截断，避免中文被切一半。
func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
