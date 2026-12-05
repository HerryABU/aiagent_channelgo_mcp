package gitstat

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// errNotFound 表示 git 没有返回该提交。
var errNotFound = errors.New("未找到该提交")

// FileChange 是提交里单个文件的增删统计；Path 为仓库相对路径。
type FileChange struct {
	Path    string `json:"path"`
	Added   int    `json:"added"`
	Deleted int    `json:"deleted"`
	Binary  bool   `json:"binary,omitempty"`
}

// Commit 描述一次提交及其改动的文件，用于「每次修改改了什么」。
type Commit struct {
	Hash      string       `json:"hash"`
	Short     string       `json:"short"`
	Author    string       `json:"author"`
	When      string       `json:"when"`
	Subject   string       `json:"subject"`
	Added     int          `json:"added"`
	Deleted   int          `json:"deleted"`
	Files     []FileChange `json:"files,omitempty"`
	FileCount int          `json:"file_count"`
	Truncated int          `json:"truncated_files,omitempty"`
}

// History 是提交明细清单，附带仓库定位信息，便于界面与 Agent 判断数据来源。
type History struct {
	Available bool     `json:"available"`
	Repo      string   `json:"repo,omitempty"`
	RepoPath  string   `json:"repo_path,omitempty"`
	Path      string   `json:"path,omitempty"`
	Source    string   `json:"source,omitempty"`
	Branch    string   `json:"branch,omitempty"`
	Scope     string   `json:"scope,omitempty"`
	Limit     int      `json:"limit"`
	Skip      int      `json:"skip"`
	Count     int      `json:"count"`
	HasMore   bool     `json:"has_more"`
	Added     int      `json:"added"`
	Deleted   int      `json:"deleted"`
	Commits   []Commit `json:"commits"`
	Error     string   `json:"error,omitempty"`
	Notes     []string `json:"notes,omitempty"`
}

// DiffLine 是补丁里的一行；Op 取 add / del / ctx。
type DiffLine struct {
	Op   string `json:"op"`
	Text string `json:"text"`
}

// Hunk 是一段差异上下文，Header 保留 @@ -a,b +c,d @@ 原文。
type Hunk struct {
	Header string     `json:"header"`
	Lines  []DiffLine `json:"lines"`
}

// FileDiff 是单个文件的完整改动内容；Truncated 表示内容超出上限被截断。
type FileDiff struct {
	Path      string `json:"path"`
	Added     int    `json:"added"`
	Deleted   int    `json:"deleted"`
	Binary    bool   `json:"binary,omitempty"`
	Hunks     []Hunk `json:"hunks"`
	Truncated bool   `json:"truncated,omitempty"`
}

const (
	maxFilesPerCommit = 200
	maxDiffLines      = 4000
	maxDiffFiles      = 20
	logFormat         = "%x01%H%x1f%h%x1f%an%x1f%aI%x1f%s"
)

// Commits 读取仓库（或其中子目录）的提交明细，逐条带文件级增删。
// sub 为空表示整仓；skip 用于界面翻页，limit 为本次返回的提交数上限。
func Commits(dir, sub string, limit, skip int) History {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	if skip < 0 {
		skip = 0
	}
	root, err := git(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return History{Error: trimErr(err), Limit: limit, Skip: skip}
	}
	root = strings.TrimSpace(root)
	h := History{Available: true, Repo: filepath.Base(root), RepoPath: root, Scope: "repository", Limit: limit, Skip: skip}
	if branch, err := git(root, "rev-parse", "--abbrev-ref", "HEAD"); err == nil {
		h.Branch = strings.TrimSpace(branch)
	}
	if sub != "" {
		h.Scope = sub
		if info, err := statDir(root, sub); err != nil || !info {
			h.Scope = sub + "（目录不存在）"
			h.Notes = []string{"该目录在仓库内不存在，未做范围过滤"}
		}
	}
	args := []string{"log", "--numstat", "--no-color", "--pretty=format:" + logFormat, "-n", strconv.Itoa(limit + 1)}
	if skip > 0 {
		args = append(args, "--skip="+strconv.Itoa(skip))
	}
	if sub != "" {
		args = append(args, "--", sub)
	}
	out, err := git(root, args...)
	if err != nil {
		h.Error = trimErr(err)
		return h
	}
	list := parseCommits(out)
	if len(list) > limit {
		// 多取一条只为判断「还有没有下一页」，不返回给调用方。
		list, h.HasMore = list[:limit], true
	}
	h.Commits = list
	h.Count = len(list)
	for _, c := range list {
		h.Added += c.Added
		h.Deleted += c.Deleted
	}
	return h
}

// statDir 判断仓库内是否存在该子目录。
func statDir(root, sub string) (bool, error) {
	info, err := os.Stat(filepath.Join(root, filepath.FromSlash(sub)))
	if err != nil {
		return false, err
	}
	return info.IsDir(), nil
}

// CommitFiles 读取单次提交的文件清单，供明细接口和 Agent 摘要使用。
func CommitFiles(dir, hash string) (Commit, error) {
	out, err := git(dir, "show", "--numstat", "--no-color", "--pretty=format:"+logFormat, "-n", "1", hash)
	if err != nil {
		return Commit{}, err
	}
	list := parseCommits(out)
	if len(list) == 0 {
		return Commit{}, errNotFound
	}
	return list[0], nil
}

// parseCommits 解析 git log --numstat 输出：\x01 起一条提交，字段用 \x1f 分隔。
func parseCommits(out string) []Commit {
	list := make([]Commit, 0, 16)
	for _, chunk := range strings.Split(out, "\x01") {
		chunk = strings.TrimLeft(chunk, "\r\n")
		if chunk == "" {
			continue
		}
		head, rest, _ := strings.Cut(chunk, "\n")
		fields := strings.Split(head, "\x1f")
		if len(fields) < 5 {
			continue
		}
		c := Commit{Hash: fields[0], Short: fields[1], Author: fields[2], When: fields[3], Subject: fields[4]}
		for _, line := range strings.Split(rest, "\n") {
			parts := strings.Split(strings.TrimRight(line, "\r"), "\t")
			if len(parts) != 3 {
				continue
			}
			fc := FileChange{Path: unquotePath(parts[2]), Added: count(parts[0]), Deleted: count(parts[1])}
			fc.Binary = parts[0] == "-" || parts[1] == "-"
			if fc.Path == "" {
				continue
			}
			c.FileCount++
			c.Added += fc.Added
			c.Deleted += fc.Deleted
			if len(c.Files) < maxFilesPerCommit {
				c.Files = append(c.Files, fc)
			} else {
				c.Truncated++
			}
		}
		list = append(list, c)
	}
	return list
}

// CommitPatch 读取一次提交的逐文件差异；path 非空时只看该文件。
func CommitPatch(dir, hash, path string, maxLines, maxFiles int) ([]FileDiff, error) {
	if maxLines <= 0 || maxLines > maxDiffLines {
		maxLines = maxDiffLines
	}
	if maxFiles <= 0 || maxFiles > maxDiffFiles {
		maxFiles = maxDiffFiles
	}
	args := []string{"show", "--format=", "--no-color", "--no-ext-diff", "--unified=3", hash}
	if strings.TrimSpace(path) != "" {
		args = append(args, "--", strings.TrimSpace(path))
	}
	out, err := git(dir, args...)
	if err != nil {
		return nil, err
	}
	diffs := parsePatch(out, maxLines, maxFiles)
	if len(diffs) == 0 && strings.TrimSpace(path) != "" {
		diffs = []FileDiff{{Path: strings.TrimSpace(path)}}
	}
	return diffs, nil
}

// parsePatch 把统一差异拆成按文件的 hunk 列表，并统计新增/删除行数。
func parsePatch(out string, maxLines, maxFiles int) []FileDiff {
	diffs := make([]FileDiff, 0, 4)
	used := 0
	var cur *FileDiff
	inHunk, stop := false, false
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimRight(raw, "\r")
		if strings.HasPrefix(line, "diff --git ") {
			inHunk = false
			if cur != nil {
				diffs = append(diffs, *cur)
			}
			if len(diffs) >= maxFiles {
				cur = nil
				stop = true
				break
			}
			cur = &FileDiff{Path: patchPath(line)}
			continue
		}
		if cur == nil {
			continue
		}
		switch {
		case strings.HasPrefix(line, "@@"):
			inHunk = true
			cur.Hunks = append(cur.Hunks, Hunk{Header: line})
			used++
		case !inHunk:
			if strings.HasPrefix(line, "Binary files") || strings.HasPrefix(line, "GIT binary patch") {
				cur.Binary = true
			}
			if strings.HasPrefix(line, "+++ ") && line != "+++ /dev/null" {
				if p := trimPathPrefix(unquotePath(strings.TrimPrefix(line, "+++ ")), "b/"); p != "" {
					cur.Path = p
				}
			} else if strings.HasPrefix(line, "--- ") && cur.Path == "" {
				if p := trimPathPrefix(unquotePath(strings.TrimPrefix(line, "--- ")), "a/"); p != "" {
					cur.Path = p
				}
			}
		case strings.HasPrefix(line, "\\"):
			continue
		default:
			if line == "" || (line[0] != '+' && line[0] != '-' && line[0] != ' ') {
				continue
			}
			if used >= maxLines {
				cur.Truncated = true
				stop = true
				break
			}
			dl := DiffLine{Op: "ctx", Text: line[1:]}
			if line[0] == '+' {
				dl.Op = "add"
				cur.Added++
			} else if line[0] == '-' {
				dl.Op = "del"
				cur.Deleted++
			}
			n := len(cur.Hunks) - 1
			cur.Hunks[n].Lines = append(cur.Hunks[n].Lines, dl)
			used++
		}
		if stop {
			break
		}
	}
	if cur != nil {
		diffs = append(diffs, *cur)
	}
	return diffs
}

// patchPath 从 "diff --git a/x b/y" 取出路径，兼容带引号的特殊文件名。
func patchPath(line string) string {
	rest := strings.TrimPrefix(line, "diff --git ")
	if strings.HasPrefix(rest, `"`) {
		// 特殊文件名会被整体加引号，如 "a/a b.txt" "b/a b.txt"。
		if _, after, ok := strings.Cut(rest, `" "`); ok {
			return trimPathPrefix(unquotePath(after), "b/")
		}
	}
	if i := strings.LastIndex(rest, " b/"); i >= 0 {
		return rest[i+3:]
	}
	fields := strings.Fields(rest)
	if len(fields) >= 2 {
		return trimPathPrefix(fields[1], "b/")
	}
	return trimPathPrefix(rest, "b/")
}

// trimPathPrefix 去掉 git 打印路径时的 a/ 或 b/ 前缀。
func trimPathPrefix(p, prefix string) string {
	return strings.TrimPrefix(strings.Trim(strings.TrimSpace(p), `"`), prefix)
}

// unquotePath 还原 git 对特殊文件名加的引号与八进制转义。
func unquotePath(p string) string {
	p = strings.TrimSpace(p)
	if len(p) >= 2 && strings.HasPrefix(p, `"`) && strings.HasSuffix(p, `"`) {
		if s, err := strconv.Unquote(p); err == nil {
			return s
		}
	}
	return p
}
