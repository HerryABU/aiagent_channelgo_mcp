// Command channelctl 提供提交纪律钩子与本地运维命令。
package main

import (
	"aiagent_channelgo_mcp/internal/config"
	"aiagent_channelgo_mcp/internal/discipline"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	switch os.Args[1] {
	case "discipline":
		disciplineCheck(os.Args[2:])
	default:
		usage()
	}
}

func usage() {
	fmt.Println("用法: channelctl discipline [-staged] [-message=<commit message>]")
	os.Exit(2)
}

func disciplineCheck(args []string) {
	fs := flag.NewFlagSet("discipline", flag.ExitOnError)
	staged := fs.Bool("staged", false, "仅检查暂存文件")
	message := fs.String("message", "", "待提交说明")
	skipCommit := fs.Bool("skip-commit", false, "跳过提交说明校验（pre-commit 阶段使用）")
	_ = fs.Parse(args)

	files := gitFiles(*staged)
	if *skipCommit {
		files = nil
		*message = ""
	}
	msg := *message
	if msg == "" && !*staged {
		out, _ := exec.Command("git", "log", "-1", "--pretty=%B").Output()
		msg = strings.TrimSpace(string(out))
	}
	cfg := config.Default()
	report, err := discipline.Run(".", cfg, files, msg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "纪律报告写入失败:", err)
		os.Exit(1)
	}
	for _, issue := range report.Issues {
		fmt.Printf("[%s] %s: %s\n", issue.Kind, issue.Target, issue.Detail)
	}
	if !report.Passed {
		fmt.Fprintln(os.Stderr, "协作纪律校验未通过，默认阻断")
		os.Exit(1)
	}
	fmt.Println("协作纪律校验通过")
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
