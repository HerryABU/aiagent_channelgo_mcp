package gitstat

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Probe 描述一次主动探测：目标目录是否存在、是否落在仓库内、仓库根与相对路径。
type Probe struct {
	Path     string `json:"path"`
	Exists   bool   `json:"exists"`
	Missing  bool   `json:"missing,omitempty"`
	IsRepo   bool   `json:"is_repo"`
	RepoRoot string `json:"repo_root,omitempty"`
	RepoName string `json:"repo_name,omitempty"`
	Branch   string `json:"branch,omitempty"`
	Sub      string `json:"sub,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// Source 标记统计来源，供 UI 说明「这份 git 数据是怎么探测到的」。
const (
	SourceBound = "bound" // 项目显式绑定的仓库路径
	SourceData  = "data"  // 项目数据目录所在仓库
	SourceRoot  = "root"  // 探测根目录下的同名工作区
	SourceCwd   = "cwd"   // 当前工作目录仓库（整仓兜底）
)

// Target 描述为一个项目主动探测 git 的输入。
type Target struct {
	Folder string
	Dir    string   // 项目数据目录，通常是 data/<folder>
	Repo   string   // 显式绑定的仓库路径，优先级最高
	Roots  []string // 额外探测根目录，其下与项目同名的目录视为工作区
	Names  []string // 参与根目录匹配的名字（文件夹、名称、别名）
	Limit  int
}

// Hit 是一个探测命中的候选，带来源说明。
type Hit struct {
	Source string `json:"source"`
	Probe  Probe  `json:"probe"`
}

const maxCandidates = 6

// Detect 主动探测 path 所在的 git 仓库：先向上逐级找 .git 标记，再用 git 复核。
// 目标目录尚未创建时，向最近的已存在上级探测，Sub 仍按原始请求路径计算，
// 这样「项目数据目录还没落盘」也能定位到它将来所属的仓库。
func Detect(path string) Probe {
	probe := Probe{Path: strings.TrimSpace(path)}
	if probe.Path == "" {
		probe.Reason = "未提供路径"
		return probe
	}
	abs, err := filepath.Abs(probe.Path)
	if err != nil {
		probe.Reason = "路径无法解析"
		return probe
	}
	probe.Path = filepath.Clean(abs)
	want := probe.Path
	start := want
	if info, err := os.Stat(want); err == nil {
		probe.Exists = true
		if !info.IsDir() {
			start = filepath.Dir(want)
		}
	} else {
		probe.Missing = true
		if parent, ok := nearestDir(want); ok {
			start = parent
		}
	}
	for dir := start; ; {
		if hasGitMark(dir) {
			if root := topLevel(dir); root != "" {
				fill(&probe, root, want)
				return probe
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	// .git 标记可能被权限或符号链接挡住，最后让 git 自己认一次。
	if root := topLevel(start); root != "" {
		fill(&probe, root, want)
		return probe
	}
	probe.Reason = "未找到 .git：该路径不在任何 git 仓库内"
	return probe
}

// nearestDir 从 path 向上找第一个真实存在的目录。
func nearestDir(path string) (string, bool) {
	for dir := filepath.Dir(path); ; {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

// fill 补齐仓库根、相对路径与分支；want 是调用方原本想探测的目录。
func fill(probe *Probe, root, want string) {
	probe.IsRepo = true
	probe.RepoRoot = root
	probe.RepoName = filepath.Base(root)
	if rel, err := filepath.Rel(root, want); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
		probe.Sub = filepath.ToSlash(rel)
	}
	if branch, err := git(root, "rev-parse", "--abbrev-ref", "HEAD"); err == nil {
		probe.Branch = strings.TrimSpace(branch)
	}
	if probe.Missing {
		probe.Reason = "目标目录尚未创建，已向上探测到所在仓库"
	}
}

// hasGitMark 判断目录下是否有 .git（目录或文件）。
func hasGitMark(dir string) bool {
	_, err := os.Lstat(filepath.Join(dir, ".git"))
	return err == nil
}

// topLevel 用 git 复核仓库根，失败返回空串。
func topLevel(dir string) string {
	out, err := git(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// Hits 按优先级列出候选：显式绑定 > 项目数据目录 > 探测根目录同名目录。
func Hits(t Target) []Hit {
	out := make([]Hit, 0, 4)
	seen := map[string]bool{}
	add := func(probe Probe, source string) {
		if !probe.IsRepo || len(out) >= maxCandidates {
			return
		}
		key := probe.RepoRoot + "|" + probe.Sub
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, Hit{Source: source, Probe: probe})
	}
	if strings.TrimSpace(t.Repo) != "" {
		add(Detect(t.Repo), SourceBound)
	}
	if strings.TrimSpace(t.Dir) != "" {
		add(Detect(t.Dir), SourceData)
	}
	names := t.Names
	if len(names) == 0 && t.Folder != "" {
		names = []string{t.Folder}
	}
	for _, root := range t.Roots {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		for _, name := range names {
			name = strings.TrimSpace(name)
			if name == "" || strings.ContainsAny(name, `/\`) {
				continue
			}
			add(Detect(filepath.Join(root, name)), SourceRoot)
		}
	}
	return out
}

// CachedResolve 在缓存窗口内复用解析结果，避免首页轮询反复探测磁盘。
func CachedResolve(t Target) Stat {
	key := strings.Join([]string{t.Folder, t.Dir, t.Repo, strings.Join(t.Roots, ","), strconv.Itoa(t.Limit)}, "|")
	mu.Lock()
	if s, ok := memory["resolve:"+key]; ok && time.Since(s.at) < cacheTTL {
		mu.Unlock()
		return s.stat
	}
	mu.Unlock()

	stat := Resolve(t)

	mu.Lock()
	memory["resolve:"+key] = snapshot{at: time.Now(), stat: stat}
	mu.Unlock()
	return stat
}

// Locate 返回 Resolve 会采用的探测点与统计快照，供提交明细与差异接口复用同一套判定。
func Locate(t Target) (Probe, Stat, bool) {
	limit := t.Limit
	if limit <= 0 || limit > maxLimit {
		limit = maxLimit
	}
	var first *Hit
	var firstStat Stat
	for _, hit := range Hits(t) {
		stat := Read(hit.Probe.RepoRoot, hit.Probe.Sub, limit)
		if !stat.Available {
			continue
		}
		stat.Source, stat.Path, stat.RepoPath = hit.Source, hit.Probe.Path, hit.Probe.RepoRoot
		if stat.Commits > 0 {
			return hit.Probe, stat, true
		}
		// 目录不存在（mapped=false）的候选只作记录，不遮蔽后面的兜底。
		if stat.Mapped && first == nil {
			saved := hit
			first, firstStat = &saved, stat
		}
	}
	if first != nil {
		return first.Probe, firstStat, true
	}
	if wd, err := os.Getwd(); err == nil {
		if probe := Detect(wd); probe.IsRepo {
			stat := Read(probe.RepoRoot, "", limit)
			if stat.Available {
				stat.Source, stat.Path = SourceCwd, probe.RepoRoot
				stat.Notes = []string{"未探测到该项目自己的工作区，暂用当前工作目录仓库整仓统计"}
				return probe, stat, true
			}
		}
	}
	return Probe{}, Stat{}, false
}

// Resolve 主动探测项目对应的仓库：优先返回「有提交」的候选；
// 候选都存在但没有提交时返回首个已映射的候选；全都落空则回退到当前工作目录仓库。
func Resolve(t Target) Stat {
	if _, stat, ok := Locate(t); ok {
		return stat
	}
	return Stat{Error: "未探测到该项目对应的 git 仓库", Notes: []string{
		"可在项目卡片的「探测 git」里指定仓库路径，或配置 git_roots / git_projects",
	}}
}
