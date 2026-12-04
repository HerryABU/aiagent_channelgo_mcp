package cli

import (
	"bufio"
	"fmt"
	"io"
	"net/url"
	"strings"
)

const helpText = `可用命令：
  login <user> <password>          登录（admin / ops / readonly）
  project <id>                     切换项目
  status                           总览指标
  projects | keys | agents         项目 / Key / Agent 列表
  rooms                            当前项目的房间列表
  room new <id> [名称] [主题]       新建房间（id 即 session_id）
  room archive <id> | restore <id> 归档 / 恢复房间
  key prompt <key_id> [明文]       生成可复制的 Agent 接入提示词
  pm new <folder> <name> [别名...]  新建项目（文件夹/名称/别名）
  pm rename <标识> <新名称>         改名，旧名保留 3 个
  pm alias <标识> <别名,别名>       修改别名
  pm delete <标识>                 删除项目（单项重大变更）
  pm folder <标识> <文件夹> <原因> 修改文件夹（需输入重大变更）
  watch [session_id]               实时事件或会话消息
  say <session_id> <text...>       以人工身份发言
  pause <agent> | resume <agent>   暂停 / 恢复投递
  actions                          行动时间线
  mem ls | mem cat <file>          记忆分片列表 / 详情
  mem set <file> <fact> <version> <commit> <text>
  arb queue | arb decide <id> <A|B|freeze> <reason> <commit>
  audit | replay <session_id>      审计查询 / 会话回放
  help | exit`

type session struct {
	client  *Client
	project string
	out     io.Writer
}

// Run 启动交互式命令循环；EOF 自动退出。
func Run(base string, in io.Reader, out io.Writer) error {
	s := &session{client: New(base), project: "default", out: out}
	fmt.Fprintln(out, "channelgo CLI 已连接", base, "输入 help 查看命令")
	sc := bufio.NewScanner(in)
	for {
		fmt.Fprint(out, "channelgo> ")
		if !sc.Scan() {
			return sc.Err()
		}
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if line == "exit" || line == "quit" {
			return nil
		}
		if err := s.dispatch(line); err != nil {
			fmt.Fprintln(out, "错误:", err)
		}
	}
}

func (s *session) dispatch(line string) error {
	parts := strings.Fields(line)
	cmd := parts[0]
	switch cmd {
	case "help":
		fmt.Fprintln(s.out, helpText)
	case "login":
		if len(parts) < 3 {
			return fmt.Errorf("用法: login <user> <password>")
		}
		data, err := s.client.Call("POST", "/v1/admin/login", map[string]any{"user": parts[1], "password": parts[2]})
		if err != nil {
			return err
		}
		s.client.Token, _ = data["token"].(string)
		fmt.Fprintln(s.out, "已登录，角色:", data["role"])
	case "project":
		if len(parts) < 2 {
			return fmt.Errorf("用法: project <id>")
		}
		s.project = parts[1]
		fmt.Fprintln(s.out, "当前项目:", s.project)
	case "status":
		return s.show("/v1/admin/summary")
	case "projects":
		return s.show("/v1/admin/projects")
	case "pm":
		return s.projectAdmin(parts)
	case "keys":
		return s.show("/v1/admin/keys")
	case "rooms":
		return s.show("/v1/admin/rooms" + s.q())
	case "room":
		return s.roomAdmin(parts)
	case "key":
		if len(parts) < 3 || parts[1] != "prompt" {
			return fmt.Errorf("用法: key prompt <key_id> [明文]")
		}
		body := map[string]any{"id": parts[2]}
		if len(parts) > 3 {
			body["secret"] = parts[3]
		}
		return s.post("/v1/admin/key/prompt", body)
	case "agents":
		return s.show("/v1/admin/agents")
	case "actions":
		return s.show("/v1/admin/actions" + s.q())
	case "audit":
		return s.show("/v1/admin/audit" + s.q())
	case "watch":
		if len(parts) > 1 {
			return s.show("/v1/admin/session" + s.q("session_id", parts[1]))
		}
		return s.show("/v1/admin/events" + s.q())
	case "pause", "resume":
		if len(parts) < 2 {
			return fmt.Errorf("用法: %s <agent>", cmd)
		}
		return s.post("/v1/admin/channel", map[string]any{"agent": parts[1], "paused": cmd == "pause", "confirm": true})
	case "say":
		if len(parts) < 3 {
			return fmt.Errorf("用法: say <session_id> <text...>")
		}
		return s.post("/v1/admin/say", map[string]any{
			"project_id": s.project, "session_id": parts[1], "text": strings.Join(parts[2:], " "), "confirm": true,
		})
	case "mem":
		return s.memory(parts)
	case "arb":
		return s.arbitration(parts)
	case "replay":
		if len(parts) < 2 {
			return fmt.Errorf("用法: replay <session_id>")
		}
		return s.show("/v1/admin/replay" + s.q("session_id", parts[1]))
	default:
		return fmt.Errorf("未知命令: %s（输入 help）", cmd)
	}
	return nil
}

func (s *session) q(extra ...string) string {
	values := url.Values{"project_id": {s.project}}
	for i := 0; i+1 < len(extra); i += 2 {
		values.Set(extra[i], extra[i+1])
	}
	return "?" + values.Encode()
}

func (s *session) show(path string) error {
	data, err := s.client.Call("GET", path, nil)
	if err != nil {
		return err
	}
	return s.print(data)
}

func (s *session) post(path string, body any) error {
	data, err := s.client.Call("POST", path, body)
	if err != nil {
		return err
	}
	return s.print(data)
}

func (s *session) print(data map[string]any) error {
	for key, value := range data {
		if lines := Lines(value); len(lines) > 0 {
			fmt.Fprintln(s.out, key+":")
			for _, line := range lines {
				fmt.Fprintln(s.out, " ", line)
			}
			continue
		}
		fmt.Fprintln(s.out, key+":", value)
	}
	return nil
}

func (s *session) changeTicket(action, identifier string, extra map[string]any) (string, error) {
	body := map[string]any{"action": action, "identifier": identifier}
	for k, v := range extra {
		body[k] = v
	}
	data, err := s.client.Call("POST", "/v1/admin/project/change/prepare", body)
	if err != nil {
		return "", err
	}
	ticket, _ := data["ticket"].(map[string]any)
	id, _ := ticket["ticket_id"].(string)
	return id, nil
}

func (s *session) roomAdmin(parts []string) error {
	if len(parts) < 2 {
		return fmt.Errorf("用法: room new <id> [名称] [主题] | room archive|restore <id>")
	}
	switch parts[1] {
	case "new":
		if len(parts) < 3 {
			return fmt.Errorf("用法: room new <id> [名称] [主题]")
		}
		body := map[string]any{"project_id": s.project, "id": parts[2], "confirm": true}
		if len(parts) > 3 {
			body["name"] = parts[3]
		}
		if len(parts) > 4 {
			body["topic"] = parts[4]
		}
		return s.post("/v1/admin/rooms", body)
	case "archive", "restore":
		if len(parts) < 3 {
			return fmt.Errorf("用法: room %s <id>", parts[1])
		}
		return s.post("/v1/admin/room/update", map[string]any{
			"project_id": s.project, "id": parts[2], "archived": parts[1] == "archive", "confirm": true,
		})
	default:
		return fmt.Errorf("未知 room 子命令: %s", parts[1])
	}
}

func (s *session) projectAdmin(parts []string) error {
	if len(parts) < 3 {
		return fmt.Errorf("用法: pm new|rename|alias|delete|folder ...")
	}
	var action, endpoint, identifier string
	var payload map[string]any
	switch parts[1] {
	case "new":
		if len(parts) < 4 {
			return fmt.Errorf("用法: pm new <folder> <name> [别名...]")
		}
		action, endpoint, identifier = "create", "/v1/admin/projects", parts[2]
		payload = map[string]any{"folder": parts[2], "name": parts[3], "aliases": parts[4:]}
	case "rename":
		if len(parts) < 4 {
			return fmt.Errorf("用法: pm rename <标识> <新名称>")
		}
		action, endpoint, identifier = "rename", "/v1/admin/project/rename", parts[2]
		payload = map[string]any{"identifier": parts[2], "name": parts[3]}
	case "alias":
		if len(parts) < 4 {
			return fmt.Errorf("用法: pm alias <标识> <别名,别名>")
		}
		aliases := strings.Split(parts[3], ",")
		action, endpoint, identifier = "aliases", "/v1/admin/project/aliases", parts[2]
		payload = map[string]any{"identifier": parts[2], "aliases": aliases}
	case "delete":
		action, endpoint, identifier = "delete", "/v1/admin/project/delete", parts[2]
		payload = map[string]any{"identifier": parts[2]}
	case "folder":
		if len(parts) < 6 || parts[len(parts)-1] != "重大变更" {
			return fmt.Errorf("用法: pm folder <标识> <文件夹> <原因...> 重大变更")
		}
		action, endpoint, identifier = "folder", "/v1/admin/project/folder", parts[2]
		payload = map[string]any{
			"identifier": parts[2], "folder": parts[3],
			"reason": strings.Join(parts[4:len(parts)-1], " "), "major_confirm": "重大变更",
		}
	default:
		return fmt.Errorf("未知 pm 子命令: %s", parts[1])
	}
	ticket, err := s.changeTicket(action, identifier, payload)
	if err != nil {
		return err
	}
	payload["ticket_id"] = ticket
	payload["confirm"] = true
	return s.post(endpoint, payload)
}

func (s *session) memory(parts []string) error {
	if len(parts) < 2 {
		return fmt.Errorf("用法: mem ls | mem cat <file> | mem set ...")
	}
	switch parts[1] {
	case "ls":
		return s.show("/v1/admin/memory" + s.q())
	case "cat":
		if len(parts) < 3 {
			return fmt.Errorf("用法: mem cat <file>")
		}
		return s.show("/v1/admin/memory/entry" + s.q("file", parts[2]))
	case "set":
		if len(parts) < 7 {
			return fmt.Errorf("用法: mem set <file> <fact> <version> <commit> <text...>")
		}
		var version int
		if _, err := fmt.Sscanf(parts[4], "%d", &version); err != nil {
			return err
		}
		return s.post("/v1/admin/memory", map[string]any{
			"project_id": s.project, "file": parts[2], "fact_id": parts[3],
			"expected_version": version, "commit": parts[5], "content": strings.Join(parts[6:], " "),
			"vendor_id": "workbuddy", "agent_name": "cli",
			"visibility": map[string]any{"domains": []string{"default"}}, "confirm": true,
		})
	default:
		return fmt.Errorf("未知 mem 子命令: %s", parts[1])
	}
}

func (s *session) arbitration(parts []string) error {
	if len(parts) < 2 {
		return fmt.Errorf("用法: arb queue | arb decide ...")
	}
	if parts[1] == "queue" {
		return s.show("/v1/admin/conflicts" + s.q())
	}
	if parts[1] == "decide" && len(parts) >= 6 {
		return s.post("/v1/admin/conflicts/decide", map[string]any{
			"project_id": s.project, "conflict_id": parts[2], "decision": parts[3],
			"reason": parts[4], "commit": parts[5], "confirm": true,
		})
	}
	return fmt.Errorf("用法: arb decide <id> <A|B|freeze> <reason> <commit>")
}
