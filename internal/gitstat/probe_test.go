package gitstat

import (
	"os"
	"path/filepath"
	"testing"
)

// TestDetectFindsRepoFromSubdir 子目录应能探测到上层仓库，并给出相对路径。
func TestDetectFindsRepoFromSubdir(t *testing.T) {
	dir := repo(t)
	write(t, dir, "web/app.js", "a\n")
	run(t, dir, "add", ".")
	run(t, dir, "commit", "-qm", "init")

	probe := Detect(filepath.Join(dir, "web"))
	if !probe.IsRepo || !probe.Exists {
		t.Fatalf("子目录应落在仓库内: %+v", probe)
	}
	if probe.Sub != "web" {
		t.Fatalf("相对路径应为 web: %q", probe.Sub)
	}
	if resolveSymlink(t, probe.RepoRoot) != resolveSymlink(t, dir) {
		t.Fatalf("仓库根应为 %s: %q", dir, probe.RepoRoot)
	}
	if probe.Branch == "" {
		t.Fatalf("应带分支名: %+v", probe)
	}
}

// TestDetectPrefersNearestRepo 嵌套仓库应命中内层而不是外层。
func TestDetectPrefersNearestRepo(t *testing.T) {
	outer := repo(t)
	write(t, outer, "a.txt", "1\n")
	run(t, outer, "add", ".")
	run(t, outer, "commit", "-qm", "init")

	inner := filepath.Join(outer, "vendor", "lib")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	run(t, inner, "init", "-q")
	run(t, inner, "config", "user.email", "t@example.com")
	run(t, inner, "config", "user.name", "T")

	probe := Detect(inner)
	if !probe.IsRepo {
		t.Fatalf("内层仓库应被识别: %+v", probe)
	}
	if resolveSymlink(t, probe.RepoRoot) != resolveSymlink(t, inner) {
		t.Fatalf("应命中最近的内层仓库 %s: %q", inner, probe.RepoRoot)
	}
	if probe.Sub != "" {
		t.Fatalf("仓库根自身不应有相对路径: %q", probe.Sub)
	}
}

// TestDetectMissingPath 不存在的路径要明确说明，而不是假装探测成功。
func TestDetectMissingPath(t *testing.T) {
	probe := Detect(filepath.Join(t.TempDir(), "nope"))
	if probe.IsRepo || probe.Exists {
		t.Fatalf("不存在的路径不应标记为仓库: %+v", probe)
	}
	if probe.Reason == "" {
		t.Fatal("应给出失败原因")
	}
}

// TestResolvePrefersCandidateWithCommits 空数据目录不能遮住真正有提交的工作区。
func TestResolvePrefersCandidateWithCommits(t *testing.T) {
	empty := repo(t) // 刚 init，没有提交
	work := repo(t)
	write(t, work, "main.go", "package main\n")
	run(t, work, "add", ".")
	run(t, work, "commit", "-qm", "init")

	root := filepath.Dir(work)
	target := Target{Dir: empty, Roots: []string{root}, Names: []string{filepath.Base(work)}, Limit: 10}
	stat := Resolve(target)
	if !stat.Available || stat.Commits != 1 {
		t.Fatalf("应选中有提交的候选: %+v", stat)
	}
	if stat.Source != SourceRoot {
		t.Fatalf("来源应为探测根目录: %q", stat.Source)
	}
}

// TestResolveDataDirScope 项目数据目录应作为仓库子目录统计。
func TestResolveDataDirScope(t *testing.T) {
	dir := repo(t)
	write(t, dir, "data/default/messages/a.json", "{}\n")
	run(t, dir, "add", ".")
	run(t, dir, "commit", "-qm", "init")

	stat := Resolve(Target{Dir: filepath.Join(dir, "data", "default"), Limit: 10})
	if !stat.Available || stat.Source != SourceData {
		t.Fatalf("应命中数据目录来源: %+v", stat)
	}
	if stat.Scope != "data/default" || stat.Commits != 1 || stat.Added != 1 {
		t.Fatalf("子目录统计不符: %+v", stat)
	}
}

// TestResolveFallsBackToCwd 项目自身没有任何仓库线索时，回退到当前工作目录仓库，并标注来源与说明。
func TestResolveFallsBackToCwd(t *testing.T) {
	stat := Resolve(Target{Dir: t.TempDir(), Limit: 10})
	if !stat.Available {
		t.Fatalf("应回退到当前工作目录仓库: %+v", stat)
	}
	if stat.Source != SourceCwd || len(stat.Notes) == 0 {
		t.Fatalf("兜底结果必须标注来源与说明: %+v", stat)
	}
}

// TestHitsIgnoresNonRepoDir 完全不在仓库内的目录不产生候选。
func TestHitsIgnoresNonRepoDir(t *testing.T) {
	if hits := Hits(Target{Dir: t.TempDir(), Limit: 10}); len(hits) != 0 {
		t.Fatalf("非仓库目录不应产生候选: %+v", hits)
	}
}

// TestDetectMissingSubdirFindsRepo 数据目录还没创建时，应向已存在上级探测到仓库。
func TestDetectMissingSubdirFindsRepo(t *testing.T) {
	dir := repo(t)
	write(t, dir, "a.txt", "1\n")
	run(t, dir, "add", ".")
	run(t, dir, "commit", "-qm", "init")

	probe := Detect(filepath.Join(dir, "data", "default"))
	if !probe.IsRepo || !probe.Missing || probe.Exists {
		t.Fatalf("应识别到仓库并标记目录未创建: %+v", probe)
	}
	if probe.Sub != "data/default" {
		t.Fatalf("相对路径应按原始请求计算: %q", probe.Sub)
	}
}

// resolveSymlink 在 Windows 上消除临时目录的短名/大小写差异。
func resolveSymlink(t *testing.T, path string) string {
	t.Helper()
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	return filepath.Clean(path)
}
