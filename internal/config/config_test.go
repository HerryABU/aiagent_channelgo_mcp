package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeFile 在目录下写入配置文件，返回文件路径。
func writeFile(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("创建目录失败: %v", err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("写入配置失败: %v", err)
	}
	return path
}

func TestNoConfigUsesDefaults(t *testing.T) {
	t.Setenv("CHANNELGO_CONFIG", "")
	t.Chdir(t.TempDir())

	cfg, path, err := LoadResolved("")
	if err != nil {
		t.Fatalf("默认加载不应报错: %v", err)
	}
	if path != "" {
		t.Fatalf("无配置文件时应回显空路径，实际 %q", path)
	}
	if cfg.Port != DefaultPort || cfg.Addr != DefaultAddr {
		t.Fatalf("默认监听应回到内置值，实际 %s:%d", cfg.Addr, cfg.Port)
	}
}

// TestPortIsConfigDriven 断言端口由配置/命令行决定，默认常量可整体替换。
func TestPortIsConfigDriven(t *testing.T) {
	t.Setenv("CHANNELGO_CONFIG", "")
	dir := t.TempDir()
	t.Chdir(dir)
	writeFile(t, dir, "channelgo.json", `{"port":19077}`)

	cfg, _, err := LoadResolved("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Port != 19077 {
		t.Fatalf("端口应来自配置文件，实际 %d", cfg.Port)
	}
	cfg.Override("", 19078)
	if cfg.Port != 19078 {
		t.Fatalf("命令行端口应覆盖配置文件，实际 %d", cfg.Port)
	}
}

func TestDiscoversDefaultFile(t *testing.T) {
	t.Setenv("CHANNELGO_CONFIG", "")
	dir := t.TempDir()
	t.Chdir(dir)
	writeFile(t, dir, "channelgo.json", `{"addr":"0.0.0.0","port":19011}`)

	cfg, path, err := LoadResolved("")
	if err != nil {
		t.Fatalf("发现默认配置失败: %v", err)
	}
	if filepath.Base(path) != "channelgo.json" {
		t.Fatalf("应使用 channelgo.json，实际 %q", path)
	}
	if cfg.Port != 19011 || cfg.Addr != "0.0.0.0" {
		t.Fatalf("配置文件未生效，实际 %s:%d", cfg.Addr, cfg.Port)
	}
}

func TestDiscoversConfigsDir(t *testing.T) {
	t.Setenv("CHANNELGO_CONFIG", "")
	dir := t.TempDir()
	t.Chdir(dir)
	writeFile(t, dir, filepath.Join("configs", "config.json"), `{"port":19012}`)

	cfg, path, err := LoadResolved("")
	if err != nil {
		t.Fatalf("发现 configs/config.json 失败: %v", err)
	}
	if !strings.HasSuffix(filepath.ToSlash(path), "configs/config.json") {
		t.Fatalf("配置路径不符合预期: %q", path)
	}
	if cfg.Port != 19012 {
		t.Fatalf("端口应为 19012，实际 %d", cfg.Port)
	}
}

// TestShippedConfigFile 保证仓库自带的 configs/config.json 可被直接修改端口，且命令行端口仍可覆盖。
func TestShippedConfigFile(t *testing.T) {
	t.Setenv("CHANNELGO_CONFIG", "")
	path := filepath.Join("..", "..", "configs", "config.json")
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("仓库默认配置应可加载: %v", err)
	}
	if cfg.Port != 18080 {
		t.Fatalf("仓库默认端口应为 18080，实际 %d", cfg.Port)
	}
	cfg.Override("", 19099)
	if cfg.Port != 19099 {
		t.Fatalf("命令行端口应覆盖配置文件端口，实际 %d", cfg.Port)
	}
}

func TestExplicitConfigWins(t *testing.T) {
	t.Setenv("CHANNELGO_CONFIG", "")
	dir := t.TempDir()
	t.Chdir(dir)
	writeFile(t, dir, "channelgo.json", `{"port":19011}`)
	writeFile(t, dir, "custom.json", `{"port":19020}`)

	cfg, path, err := LoadResolved("custom.json")
	if err != nil {
		t.Fatalf("显式配置加载失败: %v", err)
	}
	if filepath.Base(path) != "custom.json" || cfg.Port != 19020 {
		t.Fatalf("显式 --config 应优先，实际 %q/%d", path, cfg.Port)
	}
}

func TestEnvConfigPath(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	writeFile(t, dir, "env.json", `{"port":19030}`)
	t.Setenv("CHANNELGO_CONFIG", filepath.Join(dir, "env.json"))

	cfg, _, err := LoadResolved("")
	if err != nil {
		t.Fatalf("环境变量配置加载失败: %v", err)
	}
	if cfg.Port != 19030 {
		t.Fatalf("CHANNELGO_CONFIG 应生效，实际 %d", cfg.Port)
	}
}

func TestOverrideBeatsFile(t *testing.T) {
	t.Setenv("CHANNELGO_CONFIG", "")
	dir := t.TempDir()
	t.Chdir(dir)
	writeFile(t, dir, "channelgo.json", `{"addr":"127.0.0.1","port":19011}`)

	cfg, _, err := LoadResolved("")
	if err != nil {
		t.Fatalf("加载配置失败: %v", err)
	}
	cfg.Override("", 19040)
	if cfg.Port != 19040 {
		t.Fatalf("命令行端口应覆盖配置文件，实际 %d", cfg.Port)
	}
	if cfg.Addr != "127.0.0.1" {
		t.Fatalf("未指定的地址不应被清空，实际 %q", cfg.Addr)
	}

	cfg.Override("0.0.0.0", 0)
	if cfg.Addr != "0.0.0.0" || cfg.Port != 19040 {
		t.Fatalf("只覆盖地址时应保留端口，实际 %s:%d", cfg.Addr, cfg.Port)
	}
}

func TestExplicitMissingConfigFails(t *testing.T) {
	t.Setenv("CHANNELGO_CONFIG", "")
	t.Chdir(t.TempDir())

	if _, _, err := LoadResolved("nope.json"); err == nil {
		t.Fatal("显式指定的配置不存在时应报错")
	}
}

func TestInvalidPortFromFileFails(t *testing.T) {
	t.Setenv("CHANNELGO_CONFIG", "")
	dir := t.TempDir()
	t.Chdir(dir)
	writeFile(t, dir, "channelgo.json", `{"port":70000}`)

	_, _, err := LoadResolved("")
	if err == nil || !strings.Contains(err.Error(), "端口非法") {
		t.Fatalf("越界端口应被拒绝，实际 %v", err)
	}
}
