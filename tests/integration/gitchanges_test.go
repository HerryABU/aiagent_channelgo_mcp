package integration

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// tempGitRepo 建一个带两次提交的临时仓库：第二次删掉 a.txt 的一行并新增 b.txt。
func tempGitRepo(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(filepath.Join(dir, "web"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitRun(t, dir, "init", "-q")
	gitRun(t, dir, "config", "user.email", "tester@example.com")
	gitRun(t, dir, "config", "user.name", "Tester")
	gitRun(t, dir, "config", "commit.gpgsign", "false")

	writeFile(t, dir, "a.txt", "one\ntwo\nthree\n")
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-qm", "first commit")

	writeFile(t, dir, "a.txt", "one\nthree\n")
	writeFile(t, dir, "b.txt", "hello\n")
	writeFile(t, dir, "web/app.js", "let a = 1\n")
	gitRun(t, dir, "add", ".")
	gitRun(t, dir, "commit", "-qm", "drop two and add b")
	return dir
}

func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v 失败: %v\n%s", args, err, out)
	}
}

func writeFile(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// bindRepo 把 default 项目绑到给定仓库，后续读写接口据此定位。
func bindRepo(t *testing.T, h http.Handler, repo string) {
	t.Helper()
	out := decode(t, request(t, h, "POST", "/v1/admin/git/bind", adminHeaders(),
		map[string]any{"folder": "default", "path": repo, "confirm": true}))
	if out["ok"] != true {
		t.Fatalf("绑定仓库失败: %v", out)
	}
}

// history 取提交明细里的 history 字段。
func history(t *testing.T, out map[string]any) map[string]any {
	t.Helper()
	data := out["data"].(map[string]any)
	if out["ok"] != true {
		t.Fatalf("提交明细接口失败: %v", out)
	}
	return data["history"].(map[string]any)
}

// TestGitCommitsListsChangedFiles 子目录级提交明细要带文件与行级增删。
func TestGitCommitsListsChangedFiles(t *testing.T) {
	h := testServer(t).Handler()
	bindRepo(t, h, tempGitRepo(t))

	hist := history(t, decode(t, request(t, h, "GET", "/v1/admin/git/commits?folder=default&limit=10", adminHeaders(), nil)))
	if hist["available"] != true || hist["count"].(float64) != 2 {
		t.Fatalf("应返回两次提交: %v", hist)
	}
	if hist["source"] != "bound" {
		t.Fatalf("来源应标记为显式绑定: %v", hist["source"])
	}
	latest := hist["commits"].([]any)[0].(map[string]any)
	if latest["subject"] != "drop two and add b" {
		t.Fatalf("最新提交应按时间倒序: %v", latest)
	}
	if latest["added"].(float64) != 2 || latest["deleted"].(float64) != 1 {
		t.Fatalf("该提交应 +2/-1: %v", latest)
	}
	files := map[string]map[string]any{}
	for _, raw := range latest["files"].([]any) {
		f := raw.(map[string]any)
		files[f["path"].(string)] = f
	}
	if files["a.txt"]["deleted"].(float64) != 1 || files["b.txt"]["added"].(float64) != 1 {
		t.Fatalf("逐文件增删不符: %v", files)
	}
}

// TestGitCommitDiffShowsDeletedContent 单次提交要能看到被删掉的具体内容。
func TestGitCommitDiffShowsDeletedContent(t *testing.T) {
	h := testServer(t).Handler()
	bindRepo(t, h, tempGitRepo(t))

	hist := history(t, decode(t, request(t, h, "GET", "/v1/admin/git/commits?folder=default&limit=1", adminHeaders(), nil)))
	hash := hist["commits"].([]any)[0].(map[string]any)["hash"].(string)

	out := decode(t, request(t, h, "GET", "/v1/admin/git/commit?folder=default&hash="+hash+"&path=a.txt", adminHeaders(), nil))
	if out["ok"] != true {
		t.Fatalf("提交明细失败: %v", out)
	}
	data := out["data"].(map[string]any)
	diffs := data["diffs"].([]any)
	if len(diffs) != 1 {
		t.Fatalf("应返回 a.txt 的差异: %v", diffs)
	}
	diff := diffs[0].(map[string]any)
	if diff["deleted"].(float64) != 1 {
		t.Fatalf("a.txt 应删除一行: %v", diff)
	}
	deleted := ""
	for _, rawHunk := range diff["hunks"].([]any) {
		for _, rawLine := range rawHunk.(map[string]any)["lines"].([]any) {
			line := rawLine.(map[string]any)
			if line["op"] == "del" {
				deleted, _ = line["text"].(string)
			}
		}
	}
	if deleted != "two" {
		t.Fatalf("被删除的行应是 two: %q", deleted)
	}
}

// TestGitCommitAllFiles 一次返回多个文件的差异，供「改了什么」整体查看。
func TestGitCommitAllFiles(t *testing.T) {
	h := testServer(t).Handler()
	bindRepo(t, h, tempGitRepo(t))

	hist := history(t, decode(t, request(t, h, "GET", "/v1/admin/git/commits?folder=default&limit=1", adminHeaders(), nil)))
	hash := hist["commits"].([]any)[0].(map[string]any)["hash"].(string)

	out := decode(t, request(t, h, "GET", "/v1/admin/git/commit?folder=default&hash="+hash+"&all=1", adminHeaders(), nil))
	diffs := out["data"].(map[string]any)["diffs"].([]any)
	if len(diffs) != 3 {
		t.Fatalf("应返回三个文件的差异: %v", diffs)
	}
}

// TestAgentReadsGitChanges Agent 用 key 读取所属项目的提交与改动内容。
func TestAgentReadsGitChanges(t *testing.T) {
	h := testServer(t).Handler()
	bindRepo(t, h, tempGitRepo(t))

	hist := history(t, decode(t, request(t, h, "GET", "/v1/git/changes?limit=5", agentHeaders(), nil)))
	if hist["count"].(float64) != 2 {
		t.Fatalf("Agent 应读到两次提交: %v", hist)
	}
	hash := hist["commits"].([]any)[0].(map[string]any)["hash"].(string)

	out := decode(t, request(t, h, "GET", "/v1/git/commit?hash="+hash+"&all=1", agentHeaders(), nil))
	if out["ok"] != true {
		t.Fatalf("Agent 读取提交明细失败: %v", out)
	}
	data := out["data"].(map[string]any)
	if len(data["diffs"].([]any)) != 3 {
		t.Fatalf("Agent 应拿到多文件差异: %v", data["diffs"])
	}
}

// TestGitCommitsRequiresFolder 缺 folder 时明确报错，不返回空清单。
func TestGitCommitsRequiresFolder(t *testing.T) {
	h := testServer(t).Handler()
	out := decode(t, request(t, h, "GET", "/v1/admin/git/commits", adminHeaders(), nil))
	if out["ok"] == true {
		t.Fatalf("缺 folder 不应成功: %v", out)
	}
}
