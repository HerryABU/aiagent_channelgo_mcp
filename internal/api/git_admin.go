package api

import (
	"aiagent_channelgo_mcp/internal/config"
	"aiagent_channelgo_mcp/internal/gitstat"
	"aiagent_channelgo_mcp/internal/project"
	"encoding/json"
	"net/http"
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
