package cli

import (
	"aiagent_channelgo_mcp/internal/config"
	"aiagent_channelgo_mcp/internal/discipline"
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

// RunDiscipline 是合并后单二进制的 discipline 子命令，返回进程退出码。
func RunDiscipline(args []string) int {
	fs := flag.NewFlagSet("discipline", flag.ExitOnError)
	staged := fs.Bool("staged", false, "仅检查暂存文件")
	message := fs.String("message", "", "待提交说明")
	skipCommit := fs.Bool("skip-commit", false, "跳过提交说明校验")
	_ = fs.Parse(args)

	files := gitFiles(*staged)
	msg := *message
	if *skipCommit {
		files, msg = nil, ""
	}
	if msg == "" && !*staged {
		out, _ := exec.Command("git", "log", "-1", "--pretty=%B").Output()
		msg = strings.TrimSpace(string(out))
	}
	cfg := config.Default()
	report, err := discipline.Run(".", cfg, files, msg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "纪律报告写入失败:", err)
		return 1
	}
	for _, issue := range report.Issues {
		fmt.Printf("[%s] %s: %s\n", issue.Kind, issue.Target, issue.Detail)
	}
	if !report.Passed {
		fmt.Fprintln(os.Stderr, "协作纪律校验未通过，默认阻断")
		return 1
	}
	fmt.Println("协作纪律校验通过")
	return 0
}

// TUI 在 server 持续运行的同时打开文本界面；Web UI 不受影响。
func TUI(base, token string, in io.Reader, out io.Writer) error {
	s := &session{client: New(base), project: "default", out: out}
	s.client.Token = token
	fmt.Fprintln(out, "┌──────────────────────────────────────────────┐")
	fmt.Fprintln(out, "│ channelgo TUI · Web UI 与 server 持续运行    │")
	fmt.Fprintln(out, "└──────────────────────────────────────────────┘")
	renderTUI(s)
	sc := bufio.NewScanner(in)
	for {
		fmt.Fprint(out, "tui> ")
		if !sc.Scan() {
			return sc.Err()
		}
		line := strings.TrimSpace(sc.Text())
		if line == "exit" || line == "quit" {
			return nil
		}
		if line == "logs" {
			renderTUI(s)
			continue
		}
		if err := s.dispatch(line); err != nil {
			fmt.Fprintln(out, "错误:", err)
		}
		renderTUI(s)
	}
}

func renderTUI(s *session) {
	data, err := s.client.Call("GET", "/v1/admin/logs?project_id=default&limit=8", nil)
	if err != nil {
		fmt.Fprintln(s.out, "日志暂不可用:", err)
		return
	}
	fmt.Fprintln(s.out, "── 最近日志（合并系统/审计/违规/消息） ──")
	lines := Lines(data["items"])
	if len(lines) > 8 {
		lines = lines[:8]
	}
	for _, raw := range lines {
		var e struct {
			At, Level, Source, Message string
		}
		if err := json.Unmarshal([]byte(raw), &e); err != nil {
			continue
		}
		fmt.Fprintf(s.out, "  %s [%s] %s %s\n", e.At, e.Level, e.Source, e.Message)
	}
}

// Attach 在端口已占用时绑定到现有实例：显示同一日志窗口或附加 TUI。
func Attach(base, token string, tui bool, in io.Reader, out io.Writer) error {
	if tui {
		return TUI(base, token, in, out)
	}
	fmt.Fprintln(out, "channelgo 已在运行，附加到日志窗口:", base+"/logs")
	c := New(base)
	c.Token = token
	last := ""
	for {
		data, err := c.Call("GET", "/v1/admin/logs?limit=100", nil)
		if err != nil {
			return err
		}
		lines := Lines(data["items"])
		var fresh []string
		for _, line := range lines {
			if line == last {
				break
			}
			fresh = append(fresh, line)
		}
		for i := len(fresh) - 1; i >= 0; i-- {
			fmt.Fprintln(out, fresh[i])
		}
		if len(lines) > 0 {
			last = lines[0]
		}
		time.Sleep(2 * time.Second)
	}
}

func gitFiles(staged bool) []string {
	args := []string{"ls-files"}
	if staged {
		args = []string{"diff", "--cached", "--name-only"}
	}
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		return nil
	}
	var files []string
	for _, line := range strings.Split(string(out), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			files = append(files, line)
		}
	}
	return files
}
