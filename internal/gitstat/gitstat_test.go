package gitstat

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// repo 初始化临时 git 仓库并配置提交身份。
func repo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run(t, dir, "init", "-q")
	run(t, dir, "config", "user.email", "tester@example.com")
	run(t, dir, "config", "user.name", "Tester")
	run(t, dir, "config", "commit.gpgsign", "false")
	return dir
}

func run(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v 失败: %v\n%s", args, err, out)
	}
}

func write(t *testing.T, dir, name, body string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReadCountsCommitsAndLines(t *testing.T) {
	dir := repo(t)
	write(t, dir, "a.txt", "1\n2\n")
	run(t, dir, "add", "a.txt")
	run(t, dir, "commit", "-qm", "first")

	write(t, dir, "a.txt", "1\n3\n4\n")
	run(t, dir, "add", "a.txt")
	run(t, dir, "commit", "-qm", "second")

	stat := Read(dir, "", 10)
	if !stat.Available {
		t.Fatalf("仓库应可用，错误: %s", stat.Error)
	}
	if stat.Commits != 2 || stat.Files != 2 {
		t.Fatalf("提交/文件数不符: %+v", stat)
	}
	if stat.Added != 4 || stat.Deleted != 1 {
		t.Fatalf("增删行数不符（期望 +4/-1）: %+v", stat)
	}
	if stat.Branch == "" || stat.Repo == "" {
		t.Fatalf("分支与仓库名不应为空: %+v", stat)
	}
}

func TestReadSubdirectoryScope(t *testing.T) {
	dir := repo(t)
	write(t, dir, "root.txt", "root\n")
	write(t, dir, "web/app.js", "a\nb\n")
	run(t, dir, "add", ".")
	run(t, dir, "commit", "-qm", "init")

	stat := Read(dir, "web", 10)
	if !stat.Available || stat.Commits != 1 || stat.Added != 2 || stat.Deleted != 0 {
		t.Fatalf("子目录统计不符: %+v", stat)
	}
	if stat.Scope != "web" {
		t.Fatalf("Scope 应回显子目录: %q", stat.Scope)
	}
}

func TestReadMissingSubdirectoryReturnsZero(t *testing.T) {
	dir := repo(t)
	write(t, dir, "a.txt", "x\n")
	run(t, dir, "add", ".")
	run(t, dir, "commit", "-qm", "init")

	stat := Read(dir, "not-there", 10)
	if !stat.Available || stat.Commits != 0 {
		t.Fatalf("不存在的子目录应返回可用但为 0: %+v", stat)
	}
	if stat.Mapped {
		t.Fatalf("不存在的子目录不应标记为已映射: %+v", stat)
	}
}

func TestReadNonRepository(t *testing.T) {
	stat := Read(t.TempDir(), "", 10)
	if stat.Available {
		t.Fatalf("非仓库不应标记可用: %+v", stat)
	}
	if stat.Error == "" {
		t.Fatal("非仓库应带错误说明")
	}
}

func TestCachedReusesResult(t *testing.T) {
	dir := repo(t)
	write(t, dir, "a.txt", "1\n")
	run(t, dir, "add", ".")
	run(t, dir, "commit", "-qm", "init")

	first := Cached(dir, "", 10)
	if first.Commits != 1 {
		t.Fatalf("首次统计不符: %+v", first)
	}
	// 缓存窗口内新增提交不应被立刻看到（避免首页轮询刷 git）。
	write(t, dir, "b.txt", "2\n")
	run(t, dir, "add", ".")
	run(t, dir, "commit", "-qm", "second")
	if second := Cached(dir, "", 10); second.Commits != first.Commits {
		t.Fatalf("缓存窗口内结果应保持一致: %+v", second)
	}
	if fresh := Read(dir, "", 10); fresh.Commits != 2 {
		t.Fatalf("Read 应绕过缓存: %+v", fresh)
	}
}
