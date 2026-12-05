package main

import (
	"aiagent_channelgo_mcp/internal/config"
	"fmt"
	"strings"
)

// runMode 是单二进制对外暴露的顶层运行模式。
type runMode string

const (
	modeServer     runMode = "server"
	modeDiscipline runMode = "discipline"
	modeTUI        runMode = "tui"
	modeCLI        runMode = "cli"
)

// wantsHelp 识别顶层 help 子命令与 -h/--help/-help 标志。
func wantsHelp(args []string) bool {
	if len(args) > 0 && args[0] == "help" {
		return true
	}
	for _, a := range args {
		if a == "-h" || a == "--help" || a == "-help" {
			return true
		}
	}
	return false
}

// modeFromArgs 解析首个非 flag 参数作为子命令，并把该参数从剩余参数中剔除。
// 未指定子命令时默认 server，保持 ./channelgo.exe 直接启动的既有行为。
func modeFromArgs(args []string) (runMode, []string) {
	for i, a := range args {
		if strings.HasPrefix(a, "-") {
			continue
		}
		switch runMode(a) {
		case modeServer, modeDiscipline, modeTUI, modeCLI:
			rest := make([]string, 0, len(args)-1)
			rest = append(rest, args[:i]...)
			rest = append(rest, args[i+1:]...)
			return runMode(a), rest
		}
	}
	return modeServer, args
}

// usageText 返回帮助正文；端口与地址取自配置常量，不在文案里写死。
func usageText() string {
	return fmt.Sprintf(`channelgo - Agent 协作总线单二进制

用法:
  channelgo server [选项]        启动服务（默认，可直接省略 server）
  channelgo tui [选项]           启动服务并进入全屏文本界面
  channelgo cli [选项]           启动服务并进入行式文本界面
  channelgo discipline [选项]    代码纪律校验
  channelgo -help                显示本帮助

server 选项:
  -addr string   监听地址（默认 %s）
  -port int      监听端口（默认 %d；命令行优先于配置文件）
  -config string 配置文件路径
  -headless      仅起服务，不提供 Web UI
  -version       输出版本号

配置优先级: 命令行 > --config > CHANNELGO_CONFIG > configs/config.json > 内置默认值
端口不在代码中写死，始终来自上述配置链；签发 Key 生成的接入地址取自服务端实际监听地址。
`, config.DefaultAddr, config.DefaultPort)
}

// showHelp 向标准输出打印帮助。
func showHelp() { fmt.Print(usageText()) }
