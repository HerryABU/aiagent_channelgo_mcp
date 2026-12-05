// Package config 只负责加载与校验部署配置，不承载业务逻辑。
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// DefaultAddr / DefaultPort 是内置兜底值，全仓仅此一处定义；
// 运行端口一律经 命令行 > 环境变量 > 配置文件 > 此处 解析，禁止在业务代码里写死端口。
const (
	DefaultAddr = "127.0.0.1"
	DefaultPort = 18080
)

// Config 是 channelgo 的部署级配置；所有阈值集中在此处，便于纪律校验复用。
type Config struct {
	Addr              string            `json:"addr"`
	Port              int               `json:"port"`
	DataDir           string            `json:"data_dir"`
	HintsDir          string            `json:"hints_dir"`
	PubcodexDir       string            `json:"pubcodex_dir"`
	Version           string            `json:"version"`
	MaxPullLimit      int               `json:"max_pull_limit"`
	QueueSize         int               `json:"queue_size"`
	MaxFileLines      int               `json:"max_file_lines"`
	MaxDirFiles       int               `json:"max_dir_files"`
	MaxCommitFiles    int               `json:"max_commit_files"`
	ViolationFreezeAt int               `json:"violation_freeze_at"`
	BridgeGit         bool              `json:"bridge_git"`
	AdminToken        string            `json:"admin_token"`
	GitRoots          []string          `json:"git_roots"`
	GitProjects       map[string]string `json:"git_projects"`
	GitLimit          int               `json:"git_limit"`
}

// Default 返回可直接运行的默认配置。
func Default() Config {
	return Config{
		Addr: DefaultAddr, Port: DefaultPort, DataDir: "data",
		HintsDir: "hints", PubcodexDir: ".pubcodex", Version: "v0.0.10",
		MaxPullLimit: 200, QueueSize: 256, MaxFileLines: 500,
		MaxDirFiles: 10, MaxCommitFiles: 12, ViolationFreezeAt: 10,
		AdminToken: "channelgo-admin",
		// GitLimit 是首页 git 统计回溯的提交数；GitRoots 是主动探测工作区的根目录；
		// GitProjects 把项目文件夹映射到具体仓库路径，优先级高于自动探测。
		GitLimit: 200, GitRoots: []string{}, GitProjects: map[string]string{},
	}
}

// DefaultPaths 是未显式指定 --config 时按顺序查找的配置文件位置；
// 首个存在的文件生效，都不存在则使用内置默认值。
var DefaultPaths = []string{
	"channelgo.json",
	filepath.Join("configs", "channelgo.json"),
	filepath.Join("configs", "config.json"),
}

// Locate 决定实际使用的配置文件：--config 显式参数 > 环境变量 CHANNELGO_CONFIG > DefaultPaths。
// 返回空串表示没有可用配置文件，调用方按内置默认值运行。
func Locate(explicit string) string {
	if explicit != "" {
		return explicit
	}
	if p := os.Getenv("CHANNELGO_CONFIG"); p != "" {
		return p
	}
	for _, p := range DefaultPaths {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

// LoadResolved 加载配置并回显实际使用的配置文件路径（空串表示全部走内置默认值）。
func LoadResolved(explicit string) (Config, string, error) {
	path := Locate(explicit)
	cfg, err := Load(path)
	return cfg, path, err
}

// Override 用启动参数覆盖监听地址与端口；零值代表命令行未指定，保留配置文件或默认值。
func (c *Config) Override(addr string, port int) {
	if addr != "" {
		c.Addr = addr
	}
	if port != 0 {
		c.Port = port
	}
}

// Load 从 JSON 文件覆盖默认配置；缺失字段保留默认值。
func Load(path string) (Config, error) {
	cfg := Default()
	if path == "" {
		return cfg, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return cfg, fmt.Errorf("读取配置失败: %w", err)
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		return cfg, fmt.Errorf("解析配置失败: %w", err)
	}
	return cfg, cfg.Validate()
}

// Validate 拒绝明显错误的部署参数。
func (c Config) Validate() error {
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("端口非法: %d", c.Port)
	}
	if c.Addr == "" || c.MaxPullLimit < 1 || c.QueueSize < 1 {
		return fmt.Errorf("addr / max_pull_limit / queue_size 不能为空或零")
	}
	if c.MaxFileLines < 1 || c.MaxDirFiles < 1 {
		return fmt.Errorf("纪律阈值不能为零")
	}
	if c.GitLimit < 0 {
		return fmt.Errorf("git_limit 不能为负: %d", c.GitLimit)
	}
	return nil
}

// Abs 返回相对于配置基准目录的绝对路径。
func (c Config) Abs(rel string) string {
	if filepath.IsAbs(rel) {
		return rel
	}
	return filepath.Join(c.DataDir, rel)
}
