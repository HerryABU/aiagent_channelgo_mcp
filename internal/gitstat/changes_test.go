package gitstat

import (
	"strings"
	"testing"
)

// seedChanges 建一个两次提交的仓库：第二次删掉 a.txt 的一行并新增 b.txt。
func seedChanges(t *testing.T) string {
	t.Helper()
	dir := repo(t)
	write(t, dir, "a.txt", "one\ntwo\nthree\n")
	run(t, dir, "add", ".")
	run(t, dir, "commit", "-qm", "first commit")

	write(t, dir, "a.txt", "one\nthree\n")
	write(t, dir, "b.txt", "hello\nworld\n")
	run(t, dir, "add", ".")
	run(t, dir, "commit", "-qm", "drop two and add b")
	return dir
}

func TestCommitsListsFilesPerCommit(t *testing.T) {
	dir := seedChanges(t)
	h := Commits(dir, "", 10, 0)
	if !h.Available || h.Error != "" {
		t.Fatalf("仓库应可用: %+v", h)
	}
	if h.Count != 2 || h.HasMore {
		t.Fatalf("应返回 2 次提交且无下一页: %+v", h)
	}
	latest := h.Commits[0]
	if latest.Subject != "drop two and add b" {
		t.Fatalf("最新提交应按时间倒序: %+v", latest)
	}
	if latest.FileCount != 2 || len(latest.Files) != 2 {
		t.Fatalf("文件清单应含 a.txt 与 b.txt: %+v", latest)
	}
	if latest.Added != 2 || latest.Deleted != 1 {
		t.Fatalf("该提交应 +2/-1: %+v", latest)
	}
	paths := map[string]FileChange{}
	for _, f := range latest.Files {
		paths[f.Path] = f
	}
	if paths["b.txt"].Added != 2 || paths["a.txt"].Deleted != 1 {
		t.Fatalf("逐文件增删不符: %+v", paths)
	}
	if h.Added != 5 || h.Deleted != 1 {
		t.Fatalf("窗口内合计应 +5/-1: %+v", h)
	}
	if h.Branch == "" || h.Repo == "" {
		t.Fatalf("应回显仓库与分支: %+v", h)
	}
}

func TestCommitsPaging(t *testing.T) {
	dir := seedChanges(t)
	full := Commits(dir, "", 1, 0)
	if !full.HasMore {
		t.Fatalf("还有更早提交时应标记可翻页: %+v", full)
	}
	page := Commits(dir, "", 1, 1)
	if page.Count != 1 || page.Commits[0].Subject != "first commit" {
		t.Fatalf("skip=1 应拿到第一次提交: %+v", page.Commits)
	}
	if page.HasMore {
		t.Fatal("只剩一次提交时不应再标记可翻页")
	}
}

func TestCommitsSubdirectoryScope(t *testing.T) {
	dir := repo(t)
	write(t, dir, "root.txt", "root\n")
	write(t, dir, "web/app.js", "a\n")
	run(t, dir, "add", ".")
	run(t, dir, "commit", "-qm", "init")
	write(t, dir, "web/app.js", "a\nb\n")
	write(t, dir, "root.txt", "root\nmore\n")
	run(t, dir, "add", ".")
	run(t, dir, "commit", "-qm", "touch both")

	h := Commits(dir, "web", 10, 0)
	if h.Scope != "web" {
		t.Fatalf("Scope 应回显子目录: %+v", h)
	}
	for _, c := range h.Commits {
		for _, f := range c.Files {
			if !strings.HasPrefix(f.Path, "web/") {
				t.Fatalf("子目录统计不应包含 %q", f.Path)
			}
		}
	}
}

func TestCommitsMissingSubdirectoryKeepsRepo(t *testing.T) {
	dir := seedChanges(t)
	h := Commits(dir, "not-there", 10, 0)
	if !h.Available {
		t.Fatalf("目录缺失不应让仓库不可用: %+v", h)
	}
	if len(h.Notes) == 0 {
		t.Fatal("应说明未做范围过滤")
	}
}

func TestCommitsNonRepository(t *testing.T) {
	h := Commits(t.TempDir(), "", 10, 0)
	if h.Available || h.Error == "" {
		t.Fatalf("非仓库应带错误: %+v", h)
	}
}

func TestCommitFilesByHash(t *testing.T) {
	dir := seedChanges(t)
	h := Commits(dir, "", 1, 0)
	hash := h.Commits[0].Hash
	c, err := CommitFiles(dir, hash)
	if err != nil {
		t.Fatalf("按 hash 读取失败: %v", err)
	}
	if c.Hash != hash || c.FileCount != 2 {
		t.Fatalf("提交明细不符: %+v", c)
	}
}

func TestCommitPatchShowsDeletedContent(t *testing.T) {
	dir := seedChanges(t)
	hash := Commits(dir, "", 1, 0).Commits[0].Hash
	diffs, err := CommitPatch(dir, hash, "a.txt", 200, 5)
	if err != nil {
		t.Fatalf("读取差异失败: %v", err)
	}
	if len(diffs) != 1 || diffs[0].Path != "a.txt" {
		t.Fatalf("应只返回 a.txt 的差异: %+v", diffs)
	}
	d := diffs[0]
	if d.Deleted != 1 || d.Added != 0 {
		t.Fatalf("a.txt 应只删一行: %+v", d)
	}
	var deleted []string
	for _, h := range d.Hunks {
		for _, line := range h.Lines {
			if line.Op == "del" {
				deleted = append(deleted, line.Text)
			}
		}
	}
	if len(deleted) != 1 || deleted[0] != "two" {
		t.Fatalf("被删除的内容应是 two: %v", deleted)
	}
}

func TestCommitPatchAllFilesAndTruncation(t *testing.T) {
	dir := seedChanges(t)
	hash := Commits(dir, "", 1, 0).Commits[0].Hash
	diffs, err := CommitPatch(dir, hash, "", 4000, 5)
	if err != nil {
		t.Fatalf("读取差异失败: %v", err)
	}
	if len(diffs) != 2 {
		t.Fatalf("应返回两个文件的差异: %+v", diffs)
	}
	limited, err := CommitPatch(dir, hash, "", 1, 5)
	if err != nil {
		t.Fatalf("读取差异失败: %v", err)
	}
	truncated := false
	for _, d := range limited {
		truncated = truncated || d.Truncated
	}
	if !truncated {
		t.Fatalf("行数上限应触发截断: %+v", limited)
	}
}

func TestPatchPathParsesRenameAndPlain(t *testing.T) {
	cases := map[string]string{
		"diff --git a/web/app.js b/web/app.js": "web/app.js",
		"diff --git a/old.txt b/new.txt":       "new.txt",
		`diff --git "a/a b.txt" "b/a b.txt"`:   "a b.txt",
	}
	for in, want := range cases {
		if got := patchPath(in); got != want {
			t.Fatalf("patchPath(%q) = %q，期望 %q", in, got, want)
		}
	}
}

func TestCommitsUnquotesNonASCIIPaths(t *testing.T) {
	dir := repo(t)
	write(t, dir, "需求文档.md", "内容\n")
	run(t, dir, "add", ".")
	run(t, dir, "commit", "-qm", "add chinese file")

	h := Commits(dir, "", 5, 0)
	if h.Count != 1 || len(h.Commits[0].Files) != 1 {
		t.Fatalf("应有一条提交一个文件: %+v", h)
	}
	if got := h.Commits[0].Files[0].Path; got != "需求文档.md" {
		t.Fatalf("中文路径不应被转义: %q", got)
	}
	diffs, err := CommitPatch(dir, h.Commits[0].Hash, "需求文档.md", 100, 5)
	if err != nil {
		t.Fatalf("读取差异失败: %v", err)
	}
	if len(diffs) != 1 || diffs[0].Path != "需求文档.md" || diffs[0].Added != 1 {
		t.Fatalf("中文文件差异不符: %+v", diffs)
	}
}
