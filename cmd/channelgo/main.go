// Command channelgo 启动单一 HTTP 服务，Web UI 与管理 API 共用端口。
package main

import (
	"aiagent_channelgo_mcp/internal/api"
	"aiagent_channelgo_mcp/internal/cli"
	"aiagent_channelgo_mcp/internal/config"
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
	addr := flag.String("addr", "", "监听地址")
	port := flag.Int("port", 0, "监听端口")
	configPath := flag.String("config", "", "配置文件路径")
	cliMode := flag.Bool("cli", false, "启动后进入交互式 CLI")
	headless := flag.Bool("headless", false, "仅起服务，不提供 Web UI")
	version := flag.Bool("version", false, "输出版本")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		fatal(err)
	}
	if *addr != "" {
		cfg.Addr = *addr
	}
	if *port != 0 {
		cfg.Port = *port
	}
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
	ln, err := net.Listen("tcp", bind)
	if err != nil {
		fatal(fmt.Errorf("端口 %s 启动失败: %w", bind, err))
	}
	fmt.Println("channelgo", cfg.Version, "已启动")
	fmt.Println("访问地址: http://" + bind)
	fmt.Println("端口:", cfg.Port, "| 管理 API: /v1/admin | Web UI: /")
	projects := map[string]bool{}
	for _, rec := range srv.KeyRecords() {
		for _, p := range rec.Projects {
			projects[p] = true
		}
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

	if *cliMode {
		base := "http://" + bind
		if cfg.Addr == "0.0.0.0" || cfg.Addr == "::" {
			base = "http://127.0.0.1:" + strconv.Itoa(cfg.Port)
		}
		if err := cli.Run(base, os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "CLI 结束:", err)
		}
		return
	}
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	<-ch
	fmt.Println("channelgo 已停止")
}

func withoutUI(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/index.html" || r.URL.Path == "/app.js" || r.URL.Path == "/style.css" {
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
