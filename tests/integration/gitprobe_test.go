package integration

import (
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// gitProbe 用一个真实存在的 git 仓库路径验证主动探测接口。
func TestGitProbeDetectsRealRepo(t *testing.T) {
	h := testServer(t).Handler()
	repo := repoRoot(t)

	res := request(t, h, "GET", "/v1/admin/git/probe?path="+urlQuery(repo), adminHeaders(), nil)
	out := decode(t, res)
	if out["ok"] != true {
		t.Fatalf("探测接口失败: %v", out)
	}
	data := out["data"].(map[string]any)
	probe := data["probe"].(map[string]any)
	if probe["is_repo"] != true || probe["exists"] != true {
		t.Fatalf("仓库路径应被识别: %v", probe)
	}
	if probe["repo_root"] == "" || probe["branch"] == "" {
		t.Fatalf("应回显仓库根与分支: %v", probe)
	}
	stat := data["git"].(map[string]any)
	if stat["available"] != true || stat["commits"].(float64) < 1 {
		t.Fatalf("应统计到提交: %v", stat)
	}
}

// TestGitProbeReportsMissingPath 不存在的路径要给出原因而不是空结果。
func TestGitProbeReportsMissingPath(t *testing.T) {
	h := testServer(t).Handler()
	missing := filepath.Join(t.TempDir(), "nope")

	out := decode(t, request(t, h, "GET", "/v1/admin/git/probe?path="+urlQuery(missing), adminHeaders(), nil))
	probe := out["data"].(map[string]any)["probe"].(map[string]any)
	if probe["is_repo"] == true || probe["exists"] == true {
		t.Fatalf("不存在的路径不应识别为仓库: %v", probe)
	}
	if probe["reason"] == nil {
		t.Fatalf("应给出失败原因: %v", probe)
	}
}

// TestGitProbeRequiresTarget 两个参数都缺时要明确报错。
func TestGitProbeRequiresTarget(t *testing.T) {
	h := testServer(t).Handler()
	out := decode(t, request(t, h, "GET", "/v1/admin/git/probe", adminHeaders(), nil))
	if out["ok"] == true {
		t.Fatalf("缺参数不应成功: %v", out)
	}
}

// TestGitBindLifecycle 绑定后项目条目带上绑定路径，解绑后清空。
func TestGitBindLifecycle(t *testing.T) {
	h := testServer(t).Handler()
	repo := repoRoot(t)

	if out := decode(t, request(t, h, "POST", "/v1/admin/git/bind", adminHeaders(),
		map[string]any{"folder": "default", "path": repo, "confirm": true})); out["ok"] != true {
		t.Fatalf("绑定失败: %v", out)
	}
	if bound := projectGitBound(t, h); filepath.Clean(bound) != filepath.Clean(repo) {
		t.Fatalf("概览应回显绑定路径 %s: %q", repo, bound)
	}

	if out := decode(t, request(t, h, "POST", "/v1/admin/git/bind", adminHeaders(),
		map[string]any{"folder": "default", "path": "", "confirm": true})); out["ok"] != true {
		t.Fatalf("解绑失败: %v", out)
	}
	if bound := projectGitBound(t, h); bound != "" {
		t.Fatalf("解绑后不应再有绑定: %q", bound)
	}
}

// TestGitBindRejectsNonRepo 非仓库路径要拒绝，避免首页显示假数据。
func TestGitBindRejectsNonRepo(t *testing.T) {
	h := testServer(t).Handler()
	out := decode(t, request(t, h, "POST", "/v1/admin/git/bind", adminHeaders(),
		map[string]any{"folder": "default", "path": t.TempDir(), "confirm": true}))
	if out["ok"] == true {
		t.Fatalf("非仓库路径不应绑定成功: %v", out)
	}
}

// TestGitBindRequiresConfirm 绑定属于写操作，必须显式确认。
func TestGitBindRequiresConfirm(t *testing.T) {
	h := testServer(t).Handler()
	out := decode(t, request(t, h, "POST", "/v1/admin/git/bind", adminHeaders(),
		map[string]any{"folder": "default", "path": repoRoot(t)}))
	if out["ok"] == true {
		t.Fatalf("未确认的绑定不应成功: %v", out)
	}
}

// projectGitBound 读取概览里 default 项目的绑定路径。
func projectGitBound(t *testing.T, h http.Handler) string {
	t.Helper()
	out := decode(t, request(t, h, "GET", "/v1/admin/overview", adminHeaders(), nil))
	data := out["data"].(map[string]any)
	for _, raw := range data["items"].([]any) {
		item := raw.(map[string]any)
		if item["folder"] == "default" {
			bound, _ := item["git_bound"].(string)
			return bound
		}
	}
	return ""
}

// urlQuery 对路径做查询串转义，Windows 反斜杠与盘符也能安全拼接。
func urlQuery(path string) string {
	return url.QueryEscape(path)
}

// repoRoot 返回测试所在仓库的根目录（当前工作目录向上两级即仓库根）。
func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("git", "-C", wd, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatalf("测试需在有 git 的仓库内运行: %v", err)
	}
	return strings.TrimSpace(string(out))
}
