package api

import (
	"aiagent_channelgo_mcp/internal/config"
	"aiagent_channelgo_mcp/internal/gitstat"
	"aiagent_channelgo_mcp/internal/message"
	"aiagent_channelgo_mcp/internal/project"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

// gitLimit 返回首页 git 统计回溯的提交数，未配置时给 200。
func gitLimit(cfg config.Config) int {
	if cfg.GitLimit > 0 {
		return cfg.GitLimit
	}
	return 200
}

// gitTarget 汇总项目的探测输入：显式绑定 > 数据目录 > 配置的探测根目录同名工作区。
func (s *Server) gitTarget(p project.Project) gitstat.Target {
	names := append([]string{p.Folder, p.Name}, p.Aliases...)
	return gitstat.Target{
		Folder: p.Folder, Dir: s.cfg.Abs(p.Folder), Repo: s.gitb.Get(p.Folder),
		Roots: s.cfg.GitRoots, Names: names, Limit: gitLimit(s.cfg),
	}
}

// gitProbe 主动探测 git：path 模式探测任意路径，folder 模式列出该项目的全部候选来源。
func (s *Server) gitProbe(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	q := r.URL.Query()
	limit := gitLimit(s.cfg)
	out := map[string]any{"limit": limit, "roots": s.cfg.GitRoots, "dir": s.cfg.Abs("")}
	folder := strings.TrimSpace(q.Get("folder"))
	target := gitstat.Target{Folder: folder, Dir: "", Limit: limit}
	if folder != "" {
		for _, p := range s.projectReg.List() {
			if p.Folder == folder {
				target = s.gitTarget(p)
				break
			}
		}
		if target.Repo == "" {
			target.Repo = s.gitb.Get(folder)
		}
		if target.Dir == "" {
			target.Dir = s.cfg.Abs(folder)
		}
		out["folder"], out["bound"] = folder, s.gitb.Get(folder)
	}
	if path := strings.TrimSpace(q.Get("path")); path != "" {
		probe := gitstat.Detect(path)
		out["probe"] = probe
		if probe.IsRepo {
			stat := gitstat.Read(probe.RepoRoot, probe.Sub, limit)
			stat.Path, stat.Source = probe.Path, "probe"
			out["git"] = stat
		}
		ok(w, trace, out)
		return
	}
	if folder == "" {
		bad(w, trace, http.StatusBadRequest, "GIT_PROBE_REQUIRED", "需要 path 或 folder 参数", nil)
		return
	}
	hits := make([]map[string]any, 0, 4)
	for _, hit := range gitstat.Hits(target) {
		stat := gitstat.Read(hit.Probe.RepoRoot, hit.Probe.Sub, limit)
		stat.Source, stat.Path = hit.Source, hit.Probe.Path
		hits = append(hits, map[string]any{"source": hit.Source, "probe": hit.Probe, "git": stat})
	}
	out["candidates"] = hits
	out["git"] = gitstat.Resolve(target)
	ok(w, trace, out)
}

// gitBind 绑定或解绑项目与仓库路径；path 为空表示解绑，绑定需显式确认。
func (s *Server) gitBind(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	if !requireRole(w, r, "admin") || !requireConfirmWrite(w, r) {
		return
	}
	var req struct {
		Folder, Path string
	}
	_ = json.Unmarshal(bodyBytes(r), &req)
	folder := strings.TrimSpace(req.Folder)
	if folder == "" {
		bad(w, trace, http.StatusBadRequest, "FOLDER_REQUIRED", "folder 不能为空", nil)
		return
	}
	if strings.TrimSpace(req.Path) == "" {
		if err := s.gitb.Delete(folder); err != nil {
			bad(w, trace, http.StatusInternalServerError, "GIT_UNBIND_FAILED", err.Error(), nil)
			return
		}
		s.adminAudit(r, "git.unbind", map[string]any{"folder": folder})
		ok(w, trace, map[string]any{"folder": folder, "bound": ""})
		return
	}
	binding, err := s.gitb.Set(folder, req.Path, "ui")
	if err != nil {
		bad(w, trace, http.StatusBadRequest, "GIT_BIND_FAILED", err.Error(), nil)
		return
	}
	s.adminAudit(r, "git.bind", map[string]any{"folder": folder, "path": binding.Path})
	ok(w, trace, map[string]any{"binding": binding})
}

// queryInt 解析整数查询参数；非法或越界时回落到默认值，避免被构造参数压垮。
func queryInt(r *http.Request, key string, def, max int) int {
	n, err := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get(key)))
	if err != nil || n < 0 {
		return def
	}
	if max > 0 && n > max {
		return max
	}
	return n
}

// locate 复用概览的探测链，找出该项目该统计哪个仓库、哪个子目录。
func (s *Server) locate(folder string) (gitstat.Probe, gitstat.Stat, bool) {
	target := gitstat.Target{
		Folder: folder, Dir: s.cfg.Abs(folder), Repo: s.gitb.Get(folder),
		Roots: s.cfg.GitRoots, Limit: gitLimit(s.cfg),
	}
	for _, p := range s.projectReg.List() {
		if p.Folder == folder {
			target = s.gitTarget(p)
			break
		}
	}
	return gitstat.Locate(target)
}

// historyOf 读取项目仓库的提交明细；sub 为空时沿用探测到的相对路径。
func (s *Server) historyOf(folder, sub string, limit, skip int) gitstat.History {
	probe, stat, ok := s.locate(folder)
	if !ok {
		return gitstat.History{Error: stat.Error, Notes: stat.Notes, Limit: limit, Skip: skip}
	}
	if strings.TrimSpace(sub) == "" {
		sub = probe.Sub
	}
	h := gitstat.Commits(probe.RepoRoot, sub, limit, skip)
	h.Source, h.Path, h.RepoPath = stat.Source, stat.Path, probe.RepoRoot
	if h.Branch == "" {
		h.Branch = stat.Branch
	}
	return h
}

// patchOf 读取一次提交的逐文件差异；失败时返回可读原因而不是空结果。
func (s *Server) patchOf(folder, hash, path string, lines, files int) ([]gitstat.FileDiff, string) {
	probe, _, ok := s.locate(folder)
	if !ok {
		return nil, "未探测到该项目对应的 git 仓库"
	}
	diffs, err := gitstat.CommitPatch(probe.RepoRoot, hash, path, lines, files)
	if err != nil {
		return nil, err.Error()
	}
	return diffs, ""
}

// gitCommits 返回提交明细：每条提交带改动文件与行级增删，供「每次修改改了什么」页面展示。
func (s *Server) gitCommits(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	folder := strings.TrimSpace(r.URL.Query().Get("folder"))
	if folder == "" {
		bad(w, trace, http.StatusBadRequest, "GIT_FOLDER_REQUIRED", "需要 folder 参数", nil)
		return
	}
	sub := strings.TrimSpace(r.URL.Query().Get("path"))
	h := s.historyOf(folder, sub, queryInt(r, "limit", 30, 100), queryInt(r, "skip", 0, 100000))
	ok(w, trace, map[string]any{"folder": folder, "git_bound": s.gitb.Get(folder), "history": h})
}

// gitCommit 返回单次提交的文件清单，必要时内联逐文件差异内容。
func (s *Server) gitCommit(w http.ResponseWriter, r *http.Request) {
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	folder := strings.TrimSpace(r.URL.Query().Get("folder"))
	hash := strings.TrimSpace(r.URL.Query().Get("hash"))
	if folder == "" || hash == "" {
		bad(w, trace, http.StatusBadRequest, "GIT_COMMIT_REQUIRED", "需要 folder 与 hash 参数", nil)
		return
	}
	probe, _, found := s.locate(folder)
	if !found {
		bad(w, trace, http.StatusNotFound, "GIT_REPO_UNAVAILABLE", "未探测到该项目对应的 git 仓库", nil)
		return
	}
	commit, err := gitstat.CommitFiles(probe.RepoRoot, hash)
	if err != nil {
		bad(w, trace, http.StatusBadRequest, "GIT_COMMIT_UNAVAILABLE", err.Error(), nil)
		return
	}
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	diffs := []gitstat.FileDiff{}
	if path != "" || r.URL.Query().Get("all") == "1" {
		var reason string
		diffs, reason = s.patchOf(folder, hash, path, queryInt(r, "lines", 600, 4000), queryInt(r, "files", 6, 20))
		if reason != "" {
			bad(w, trace, http.StatusBadRequest, "GIT_DIFF_FAILED", reason, nil)
			return
		}
	}
	ok(w, trace, map[string]any{"folder": folder, "repo": probe.RepoRoot, "hash": commit.Hash, "commit": commit, "diffs": diffs})
}

// agentGitChanges 让 Agent 用 key 直接读取所属项目的提交明细，无需管理端口令。
func (s *Server) agentGitChanges(w http.ResponseWriter, r *http.Request) {
	_, pid, _, sw, trace := agentCtx(r)
	sub := strings.TrimSpace(r.URL.Query().Get("path"))
	h := s.historyOf(pid, sub, queryInt(r, "limit", 20, 100), queryInt(r, "skip", 0, 100000))
	data := s.withHints(r, map[string]any{"project_id": pid, "history": h}, sw, hintMode(r))
	ok(w, trace, data)
}

// agentGitCommit 让 Agent 读取单次提交的改动内容，path 为空时按 all=1 返回多文件差异。
func (s *Server) agentGitCommit(w http.ResponseWriter, r *http.Request) {
	_, pid, _, sw, trace := agentCtx(r)
	hash := strings.TrimSpace(r.URL.Query().Get("hash"))
	if hash == "" {
		s.reject(w, r, trace, sw, &message.Error{Code: "GIT_COMMIT_REQUIRED", Message: "需要 hash 参数"})
		return
	}
	probe, _, found := s.locate(pid)
	if !found {
		s.reject(w, r, trace, sw, &message.Error{Code: "GIT_REPO_UNAVAILABLE", Message: "未探测到该项目对应的 git 仓库"})
		return
	}
	commit, err := gitstat.CommitFiles(probe.RepoRoot, hash)
	if err != nil {
		s.reject(w, r, trace, sw, &message.Error{Code: "GIT_COMMIT_UNAVAILABLE", Message: err.Error()})
		return
	}
	path := strings.TrimSpace(r.URL.Query().Get("path"))
	diffs := []gitstat.FileDiff{}
	if path != "" || r.URL.Query().Get("all") == "1" {
		var reason string
		diffs, reason = s.patchOf(pid, hash, path, queryInt(r, "lines", 600, 4000), queryInt(r, "files", 6, 20))
		if reason != "" {
			s.reject(w, r, trace, sw, &message.Error{Code: "GIT_DIFF_FAILED", Message: reason})
			return
		}
	}
	data := s.withHints(r, map[string]any{"project_id": pid, "repo": probe.RepoRoot, "commit": commit, "diffs": diffs}, sw, hintMode(r))
	ok(w, trace, data)
}
