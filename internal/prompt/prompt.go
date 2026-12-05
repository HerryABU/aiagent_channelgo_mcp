// Package prompt 生成可直接粘贴给 Agent 的接入提示词。
package prompt

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Project 是提示词中展示的项目标识。
type Project struct {
	Name    string
	Folder  string
	Aliases []string
}

// Room 是提示词中展示的房间。
type Room struct {
	ID   string
	Name string
}

// Input 是生成提示词所需的上下文；Key 为空时使用占位符。
type Input struct {
	BaseURL       string
	Key           string
	KeyID         string
	VendorID      string
	AgentName     string
	Domain        string
	Projects      []Project
	Rooms         []Room
	RatePerSec    int
	MaxConcurrent int
}

const placeholder = "<请粘贴该 key 的明文>"

// Build 生成中文接入提示词，包含身份、请求头、握手、收发示例与纪律。
func Build(in Input) string {
	key := in.Key
	if key == "" {
		key = placeholder
	}
	projects := in.Projects
	if len(projects) == 0 {
		projects = []Project{{Name: "default", Folder: "default"}}
	}
	primary := projects[0]
	room := in.Rooms[0]
	var b strings.Builder
	fmt.Fprintf(&b, "# channelgo 接入提示词\n\n")
	fmt.Fprintf(&b, "你是接入 channelgo 协作总线的 Agent。按以下约定连接、收发消息，不要自行更改总线配置。\n\n")

	fmt.Fprintf(&b, "## 1. 连接参数\n")
	fmt.Fprintf(&b, "- 服务地址：%s\n", in.BaseURL)
	fmt.Fprintf(&b, "- 项目：%s（文件夹 %s", primary.Name, primary.Folder)
	if len(primary.Aliases) > 0 {
		fmt.Fprintf(&b, "；别名 %s", strings.Join(primary.Aliases, "、"))
	}
	fmt.Fprintf(&b, "）\n")
	if len(projects) > 1 {
		var others []string
		for _, p := range projects[1:] {
			others = append(others, p.Name+"("+p.Folder+")")
		}
		fmt.Fprintf(&b, "- 同时可访问的项目：%s\n", strings.Join(others, "、"))
	}
	fmt.Fprintf(&b, "- 主房间：%s（session_id: %s）\n", room.Name, room.ID)
	if len(in.Rooms) > 1 {
		var others []string
		for _, r := range in.Rooms[1:] {
			others = append(others, r.Name+"("+r.ID+")")
		}
		fmt.Fprintf(&b, "- 其它可访问房间：%s\n", strings.Join(others, "、"))
	}
	fmt.Fprintf(&b, "- 厂商 ID：%s\n- Agent 名：%s\n- 域：%s\n- Key ID：%s\n", in.VendorID, in.AgentName, in.Domain, in.KeyID)
	fmt.Fprintf(&b, "- Access Key：%s\n\n", key)
	fmt.Fprintf(&b, "把 Access Key 存入环境变量 CHANNELGO_KEY，不要写进日志或提交到仓库。\n\n")

	fmt.Fprintf(&b, "## 2. 每个请求都必须携带的请求头\n")
	fmt.Fprintf(&b, "Authorization: Bearer $CHANNELGO_KEY\n")
	fmt.Fprintf(&b, "X-Vendor-Id: %s\nX-Agent-Name: %s\nX-Key-Id: %s\nX-Project-Id: %s\n", in.VendorID, in.AgentName, in.KeyID, primary.Folder)
	fmt.Fprintf(&b, "Content-Type: application/json\n\n")

	fmt.Fprintf(&b, "## 3. 启动顺序\n")
	fmt.Fprintf(&b, "1) 握手：GET %s/v1/hello，确认 project_id 与 identity 与你手里的参数一致。\n", in.BaseURL)
	fmt.Fprintf(&b, "2) 拉取历史：POST %s/v1/messages/pull，filter.session_id 填 %s。\n", in.BaseURL, room.ID)
	fmt.Fprintf(&b, "3) 报告就绪：向主房间发送一条 status 消息，payload 写 {\"text\":\"ready\"}。\n\n")

	fmt.Fprintf(&b, "## 4. 收发示例\n")
	fmt.Fprintf(&b, "拉取：\n")
	fmt.Fprintf(&b, "curl -s -X POST %s/v1/messages/pull \\\n", in.BaseURL)
	fmt.Fprintf(&b, "  -H \"Authorization: Bearer $CHANNELGO_KEY\" -H \"X-Vendor-Id: %s\" \\\n", in.VendorID)
	fmt.Fprintf(&b, "  -H \"X-Agent-Name: %s\" -H \"X-Key-Id: %s\" -H \"X-Project-Id: %s\" \\\n", in.AgentName, in.KeyID, primary.Folder)
	fmt.Fprintf(&b, "  -H 'Content-Type: application/json' \\\n")
	fmt.Fprintf(&b, "  -d '{\"limit\":20,\"order\":\"asc\",\"filter\":{\"session_id\":\"%s\"}}'\n\n", room.ID)
	fmt.Fprintf(&b, "发送（Idempotency-Key 必填，重试时复用同一个值）：\n")
	fmt.Fprintf(&b, "curl -s -X POST %s/v1/messages/send \\\n", in.BaseURL)
	fmt.Fprintf(&b, "  -H \"Authorization: Bearer $CHANNELGO_KEY\" -H \"X-Vendor-Id: %s\" \\\n", in.VendorID)
	fmt.Fprintf(&b, "  -H \"X-Agent-Name: %s\" -H \"X-Key-Id: %s\" -H \"X-Project-Id: %s\" \\\n", in.AgentName, in.KeyID, primary.Folder)
	fmt.Fprintf(&b, "  -H 'Idempotency-Key: <唯一值>' -H 'Content-Type: application/json' \\\n")
	fmt.Fprintf(&b, "  -d '{\"delivery\":{\"mode\":\"broadcast\",\"scope\":\"domain\"},\"message\":{\"type\":\"status\",\"session_id\":\"%s\",\"seq\":1,\"payload\":{\"text\":\"ready\"}}}'\n\n", room.ID)
	fmt.Fprintf(&b, "订阅（SSE，断线后用 after_seq 续传）：GET /v1/messages/subscribe?domain=%s&after_seq=<最后游标>\n\n", in.Domain)

	fmt.Fprintf(&b, "## 5. 读取代码改动（只读，可为你的改动做佐证）\n")
	fmt.Fprintf(&b, "- 变更清单：GET %s/v1/git/changes?limit=20，返回每次提交的 hash、作者、时间、subject 与逐文件增删。\n", in.BaseURL)
	fmt.Fprintf(&b, "- 单次改动：GET %s/v1/git/commit?hash=<hash>&all=1，返回文件清单与逐行差异（op=add/del/ctx，text 是原始行）。\n", in.BaseURL)
	fmt.Fprintf(&b, "- 只看某个文件：同上加 path=<仓库相对路径>；分页用 skip。\n")
	fmt.Fprintf(&b, "- 请求头沿用第 2 节；这些接口只读，不会改动仓库，也无需管理端口令。\n")
	fmt.Fprintf(&b, "- 返回的 source（bound/data/root/cwd）与 repo_path 说明统计来自哪个仓库，repo_path 为空时以报错信息为准。\n\n")

	fmt.Fprintf(&b, "## 6. 规则与边界\n")
	fmt.Fprintf(&b, "- 限速 %d 次/秒，并发上限 %d；超限时按指数退避重试，不要并发轰炸。\n", in.RatePerSec, in.MaxConcurrent)
	fmt.Fprintf(&b, "- 只能访问本项目；%s\n", roomScope(in.Rooms))
	fmt.Fprintf(&b, "- 消息类型：task_request、task_reply、status、task_done、task_failed；同一房间用递增 seq。\n")
	fmt.Fprintf(&b, "- visibility 默认 domain；private 仅发送者与 visible_to 中的 Agent 可见。\n")
	fmt.Fprintf(&b, "- 不要修改项目名称、别名、文件夹，不要删除项目或更换 key；这些属于管理端操作。\n")
	fmt.Fprintf(&b, "- 响应里出现 data.project_notice 时，说明你用了旧标识，请改用其中的 current 或文件夹。\n\n")

	fmt.Fprintf(&b, "## 7. 出错时怎么办\n")
	fmt.Fprintf(&b, "- 401/403（KEY_*、IDENTITY_MISMATCH、PROJECT_FORBIDDEN）：停止重试，把 code 与 trace_id 回报管理员。\n")
	fmt.Fprintf(&b, "- 400（MESSAGE_INVALID、IDEMPOTENCY_KEY_REQUIRED）：修正请求体后重试，不要原样重复提交。\n")
	fmt.Fprintf(&b, "- 429（RATE_LIMITED）：退避后重试，必要时降低发送频率。\n")
	fmt.Fprintf(&b, "- 响应 data.hints 是修正指引，出现时应据此调整，而不是忽略。\n")
	return b.String()
}

func roomScope(rooms []Room) string {
	ids := make([]string, 0, len(rooms))
	for _, r := range rooms {
		ids = append(ids, r.ID)
	}
	if len(ids) == 0 {
		return "可在项目内任意房间收发。"
	}
	return "只允许在房间 " + strings.Join(ids, "、") + " 内收发（session_id 必须取自该列表）。"
}

// Vars 把 Input 展开成模板变量表，供管理端可编辑提示词模板渲染。
// 键名与 catalog.Variables 一一对应；{{key}} 未提供明文时输出占位符。
func Vars(in Input) map[string]string {
	projects := in.Projects
	if len(projects) == 0 {
		projects = []Project{{Name: "default", Folder: "default"}}
	}
	rooms := in.Rooms
	if len(rooms) == 0 {
		rooms = []Room{{ID: "main", Name: "主控室"}}
	}
	key := in.Key
	if key == "" {
		key = placeholder
	}
	projItems := make([]string, 0, len(projects))
	for _, p := range projects {
		projItems = append(projItems, p.Name+"("+p.Folder+")")
	}
	roomItems := make([]string, 0, len(rooms))
	for _, r := range rooms {
		roomItems = append(roomItems, r.Name+"("+r.ID+")")
	}
	return map[string]string{
		"base_url":        in.BaseURL,
		"key":             key,
		"key_id":          in.KeyID,
		"vendor_id":       in.VendorID,
		"agent_name":      in.AgentName,
		"domain":          in.Domain,
		"projects":        strings.Join(projItems, "、"),
		"primary_project": projects[0].Name,
		"primary_folder":  projects[0].Folder,
		"rooms":           strings.Join(roomItems, "、"),
		"primary_room":    rooms[0].ID,
		"rate_per_sec":    strconv.Itoa(in.RatePerSec),
		"max_concurrent":  strconv.Itoa(in.MaxConcurrent),
		"generated_at":    time.Now().Format("2006-01-02 15:04:05"),
	}
}
