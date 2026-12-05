// Command channelgo 是合并后的单二进制：server / 日志窗口 / TUI / discipline 子命令。
package main

import (
	"aiagent_channelgo_mcp/internal/api"
	"aiagent_channelgo_mcp/internal/cli"
	"aiagent_channelgo_mcp/internal/config"
	"aiagent_channelgo_mcp/internal/tui"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
)

func main() {
	args := os.Args[1:]
	if wantsHelp(args) {
		showHelp()
		return
	}
	mode, rest := modeFromArgs(args)
	if mode == modeDiscipline {
		os.Exit(cli.RunDiscipline(rest))
	}

	// 子命令与 flag 共用同一个 FlagSet：解析剔除子命令后的参数。
	fs := flag.NewFlagSet(string(mode), flag.ContinueOnError)
	addr := fs.String("addr", "", "监听地址")
	port := fs.Int("port", 0, "监听端口")
	configPath := fs.String("config", "", "配置文件路径")
	tuiMode := fs.Bool("tui", false, "启动后进入 TUI（Web UI 保持运行）")
	cliMode := fs.Bool("cli", false, "--tui 的兼容别名")
	headless := fs.Bool("headless", false, "仅起服务，不提供 Web UI")
	version := fs.Bool("version", false, "输出版本")
	if err := fs.Parse(rest); err != nil {
		fatal(err)
	}
	// server 子命令显式启动服务；tui/cli 子命令等价于 --tui/--cli。
	if mode == modeTUI || mode == modeCLI {
		*tuiMode = true
	}

	cfg, cfgPath, err := config.LoadResolved(*configPath)
	if err != nil {
		fatal(err)
	}
	// 命令行优先级最高：显式 --addr/--port 覆盖配置文件与默认值。
	cfg.Override(*addr, *port)
	if err := cfg.Validate(); err != nil {
		fatal(err)
	}
	if *version {
		fmt.Println(cfg.Version)
		return
	}

	srv, err := api.New(cfg)
	if err != nil {
		fatal(err)
	}
	bind := net.JoinHostPort(cfg.Addr, strconv.Itoa(cfg.Port))
	base := baseURL(cfg)
	ln, err := net.Listen("tcp", bind)
	if err != nil {
		fmt.Println("服务已在运行，附加到同一日志窗口:", base+"/logs")
		if *tuiMode || *cliMode {
			if err := tui.Run(base, cfg.AdminToken); err != nil {
				fmt.Fprintln(os.Stderr, "TUI 结束:", err)
			}
			return
		}
		if err := cli.Attach(base, cfg.AdminToken, os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "附加失败:", err)
		}
		return
	}

	fmt.Println("channelgo", cfg.Version, "已启动")
	if cfgPath != "" {
		fmt.Println("配置文件:", cfgPath)
	} else {
		fmt.Println("配置文件: 无（使用内置默认值，可用 --config 指定）")
	}
	fmt.Println("访问地址:", base)
	fmt.Println("日志窗口:", base+"/logs")
	fmt.Println("端口:", cfg.Port, "| 管理 API: /v1/admin | Web UI: /")
	srv.Log("info", "server", "channelgo "+cfg.Version+" 已启动，端口 "+strconv.Itoa(cfg.Port))
	srv.Log("info", "server", "监听 "+bind+"，配置来源 "+cfgSource(cfgPath))
	srv.Log("info", "server", "统一日志窗口已就绪: "+base+"/logs")
	projects := map[string]bool{}
	for _, p := range srv.ProjectList() {
		projects[p.Folder] = true
	}
	list := make([]string, 0, len(projects))
	for p := range projects {
		list = append(list, p)
	}
	fmt.Println("当前项目:", strings.Join(list, ","))

	handler := srv.Handler()
	if *headless {
		handler = withoutUI(handler)
	}
	go func() {
		if err := http.Serve(ln, handler); err != nil && err != http.ErrServerClosed {
			fmt.Fprintln(os.Stderr, "服务异常:", err)
		}
	}()

	if *tuiMode || *cliMode {
		if err := tui.Run(base, cfg.AdminToken); err != nil {
			fmt.Fprintln(os.Stderr, "TUI 结束:", err)
		}
		return
	}
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	<-ch
	fmt.Println("channelgo 已停止")
}

func baseURL(cfg config.Config) string {
	if cfg.Addr == "0.0.0.0" || cfg.Addr == "::" {
		return "http://127.0.0.1:" + strconv.Itoa(cfg.Port)
	}
	return "http://" + net.JoinHostPort(cfg.Addr, strconv.Itoa(cfg.Port))
}

// cfgSource 把配置来源翻译成日志里的可读描述。
func cfgSource(path string) string {
	if path == "" {
		return "内置默认值"
	}
	return path
}

func withoutUI(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/logs" || r.URL.Path == "/index.html" || r.URL.Path == "/login" || r.URL.Path == "/app.js" || r.URL.Path == "/style.css" {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "启动失败:", err)
	os.Exit(1)
}
