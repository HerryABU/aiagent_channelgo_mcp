// Package gitstat 只读本地 git 仓库的提交与行变更，供首页概览展示。
// 不修改仓库、不触发任何写操作；无 git 或不是仓库时降级为不可用。
package gitstat

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Stat 描述仓库（或其中子目录）最近若干次提交的规模。
type Stat struct {
	Available bool     `json:"available"`
	Mapped    bool     `json:"mapped"`
	Repo      string   `json:"repo,omitempty"`
	RepoPath  string   `json:"repo_path,omitempty"`
	Path      string   `json:"path,omitempty"`
	Source    string   `json:"source,omitempty"`
	Branch    string   `json:"branch,omitempty"`
	Scope     string   `json:"scope,omitempty"`
	Commits   int      `json:"commits"`
	Files     int      `json:"files"`
	Added     int      `json:"added"`
	Deleted   int      `json:"deleted"`
	Error     string   `json:"error,omitempty"`
	Notes     []string `json:"notes,omitempty"`
}

const (
	runTimeout = 3 * time.Second
	cacheTTL   = 20 * time.Second
	maxLimit   = 500
)

type snapshot struct {
	at   time.Time
	stat Stat
}

var (
	mu     sync.Mutex
	memory = map[string]snapshot{}
)

// Cached 在 cacheTTL 内复用结果，避免首页轮询反复调用 git。
func Cached(dir, sub string, limit int) Stat {
	key := dir + "|" + sub + "|" + strconv.Itoa(limit)
	mu.Lock()
	if s, ok := memory[key]; ok && time.Since(s.at) < cacheTTL {
		mu.Unlock()
		return s.stat
	}
	mu.Unlock()

	stat := Read(dir, sub, limit)

	mu.Lock()
	memory[key] = snapshot{at: time.Now(), stat: stat}
	mu.Unlock()
	return stat
}

// Read 直接读取统计（不走缓存）；sub 为空表示整仓，limit 为最多扫描的提交数。
func Read(dir, sub string, limit int) Stat {
	if limit <= 0 || limit > maxLimit {
		limit = maxLimit
	}
	root, err := git(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return Stat{Error: trimErr(err)}
	}
	root = strings.TrimSpace(root)
	stat := Stat{Available: true, Mapped: true, Repo: filepath.Base(root), RepoPath: root, Scope: "repository"}
	if branch, err := git(root, "rev-parse", "--abbrev-ref", "HEAD"); err == nil {
		stat.Branch = strings.TrimSpace(branch)
	}
	if sub != "" {
		stat.Scope = sub
		if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(sub))); err != nil || !info.IsDir() {
			// 子目录不存在时统计为 0，但不伪装成仓库不可用。
			stat.Mapped = false
			stat.Scope = sub + "（目录不存在）"
			return stat
		}
	}
	args := []string{"log", "--numstat", "--pretty=format:%x01", "-n", strconv.Itoa(limit)}
	if sub != "" {
		args = append(args, "--", sub)
	}
	out, err := git(root, args...)
	if err != nil {
		stat.Error = trimErr(err)
		return stat
	}
	scanNumstat(out, &stat)
	return stat
}

// scanNumstat 解析 git log --numstat 输出：\x01 标记一次提交，其余为「增 删 路径」。
func scanNumstat(out string, stat *Stat) {
	sc := bufio.NewScanner(strings.NewReader(out))
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "\x01") {
			stat.Commits++
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) != 3 {
			continue
		}
		stat.Files++
		stat.Added += count(parts[0])
		stat.Deleted += count(parts[1])
	}
}

// count 把 numstat 的行数列转成整数；二进制文件的 "-" 记为 0。
func count(v string) int {
	if v == "-" {
		return 0
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0
	}
	return n
}

// git 在 dir 下执行只读 git 命令，超时即放弃。
func git(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
	defer cancel()
	// core.quotepath=false：中文文件名直接输出，避免被转成 \\344\\270\\255 这类八进制转义。
	full := append([]string{"-c", "core.quotepath=false", "-C", dir}, args...)
	cmd := exec.CommandContext(ctx, "git", full...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errOut.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", errors.New(msg)
	}
	return out.String(), nil
}

// trimErr 把 git 的原始报错压缩成一行，避免撑爆接口响应。
func trimErr(err error) string {
	msg := strings.Join(strings.Fields(err.Error()), " ")
	if len(msg) > 200 {
		msg = msg[:200] + "…"
	}
	return msg
}
