// Package api 实现 Agent 接入接口与管理 API；不承载业务规则。
package api

import (
	"aiagent_channelgo_mcp/internal/audit"
	"aiagent_channelgo_mcp/internal/catalog"
	"aiagent_channelgo_mcp/internal/config"
	"aiagent_channelgo_mcp/internal/gitstat"
	"aiagent_channelgo_mcp/internal/hints"
	"aiagent_channelgo_mcp/internal/identity"
	"aiagent_channelgo_mcp/internal/memory"
	"aiagent_channelgo_mcp/internal/message"
	"aiagent_channelgo_mcp/internal/project"
	"aiagent_channelgo_mcp/internal/room"
	"embed"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

//go:embed web/dist
var webDist embed.FS

// Server 聚合总线各能力，仅通过 HTTP 对外暴露。
type Server struct {
	cfg           config.Config
	keys          *identity.Registry
	projectReg    *project.Registry
	changeTickets *project.TicketStore
	hints         *hints.Store
	store         *message.Store
	bus           *message.Bus
	rooms         *room.Store
	mem           *memory.Store
	audit         *audit.Store
	logs          *audit.LogBuffer
	gitb          *gitstat.BindingStore
	cat           *catalog.Store
	roles         map[string]string
	buckets       map[string]*bucket
	bucketMu      sync.Mutex
}

type bucket struct {
	tokens int
	last   time.Time
}

// New 构建服务端依赖。
func New(cfg config.Config) (*Server, error) {
	keys, err := identity.NewRegistry(cfg.Abs("keys.json"))
	if err != nil {
		return nil, err
	}
	projects, err := project.NewRegistry(cfg.Abs("projects.json"))
	if err != nil {
		return nil, err
	}
	hs, err := hints.Load(cfg.HintsDir)
	if err != nil {
		return nil, err
	}
	store, err := message.NewStore(cfg.Abs("messages"))
	if err != nil {
		return nil, err
	}
	rooms, err := room.NewStore(cfg.Abs("rooms.json"))
	if err != nil {
		return nil, err
	}
	mem, err := memory.NewStore(cfg.PubcodexDir)
	if err != nil {
		return nil, err
	}
	aud, err := audit.NewStore(cfg.Abs("audit"))
	if err != nil {
		return nil, err
	}
	gitb, err := gitstat.NewBindingStore(cfg.Abs("git_bindings.json"))
	if err != nil {
		return nil, err
	}
	for folder, path := range cfg.GitProjects {
		_ = gitb.Seed(folder, path)
	}
	cat, err := catalog.New(cfg.Abs("catalog.json"))
	if err != nil {
		return nil, err
	}
	return &Server{
		cfg: cfg, keys: keys, projectReg: projects, changeTickets: project.NewTicketStore(), hints: hs, store: store, bus: message.NewBus(store, cfg.QueueSize),
		rooms: rooms, mem: mem, audit: aud, logs: audit.NewLogBuffer(), gitb: gitb, cat: cat, buckets: map[string]*bucket{},
		roles: map[string]string{
			cfg.AdminToken: "admin", "channelgo-ops": "ops", "channelgo-readonly": "readonly",
		},
	}, nil
}

// KeyRecords 返回 key 签发记录快照，供启动横幅展示项目列表。
func (s *Server) KeyRecords() []identity.KeyRecord { return s.keys.List() }

// Log 写入统一日志窗口的系统日志流。
func (s *Server) Log(level, source, message string) { s.logs.Add(level, source, message) }

// ProjectList 返回项目登记表快照，供启动横幅展示。
func (s *Server) ProjectList() []project.Project { return s.projectReg.List() }

// Handler 注册全部路由；Agent 路径与管理路径共用同一端口。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/hello", s.withAgent(s.hello))
	mux.HandleFunc("POST /v1/messages/send", s.withAgent(s.send))
	mux.HandleFunc("POST /v1/messages/pull", s.withAgent(s.pull))
	mux.HandleFunc("GET /v1/messages/subscribe", s.withAgent(s.subscribe))
	mux.HandleFunc("POST /v1/agents/subscribe", s.withAgent(s.agentSubscribe))
	mux.HandleFunc("GET /v1/git/changes", s.withAgent(s.agentGitChanges))
	mux.HandleFunc("GET /v1/git/commit", s.withAgent(s.agentGitCommit))
	mux.HandleFunc("POST /v1/admin/login", s.login)
	mux.HandleFunc("GET /v1/admin/summary", s.withAdmin(s.summary))
	mux.HandleFunc("GET /v1/admin/overview", s.withAdmin(s.overview))
	mux.HandleFunc("GET /v1/admin/git/probe", s.withAdmin(s.gitProbe))
	mux.HandleFunc("POST /v1/admin/git/bind", s.withAdmin(s.gitBind))
	mux.HandleFunc("GET /v1/admin/git/commits", s.withAdmin(s.gitCommits))
	mux.HandleFunc("GET /v1/admin/git/commit", s.withAdmin(s.gitCommit))
	mux.HandleFunc("GET /v1/admin/projects", s.withAdmin(s.projects))
	mux.HandleFunc("POST /v1/admin/projects", s.withAdmin(s.createProject))
	mux.HandleFunc("POST /v1/admin/project/rename", s.withAdmin(s.renameProject))
	mux.HandleFunc("POST /v1/admin/project/aliases", s.withAdmin(s.setProjectAliases))
	mux.HandleFunc("POST /v1/admin/project/delete", s.withAdmin(s.deleteProject))
	mux.HandleFunc("POST /v1/admin/project/folder", s.withAdmin(s.changeProjectFolder))
	mux.HandleFunc("POST /v1/admin/project/change/prepare", s.withAdmin(s.prepareProjectChange))
	mux.HandleFunc("GET /v1/admin/keys", s.withAdmin(s.listKeys))
	mux.HandleFunc("POST /v1/admin/keys", s.withAdmin(s.issueKey))
	mux.HandleFunc("POST /v1/admin/key/status", s.withAdmin(s.changeKeyStatus))
	mux.HandleFunc("POST /v1/admin/key/rotate", s.withAdmin(s.rotateKey))
	mux.HandleFunc("POST /v1/admin/key/update", s.withAdmin(s.updateKey))
	mux.HandleFunc("POST /v1/admin/key/prompt", s.withAdmin(s.keyPrompt))
	mux.HandleFunc("GET /v1/admin/rooms", s.withAdmin(s.roomsList))
	mux.HandleFunc("POST /v1/admin/rooms", s.withAdmin(s.createRoom))
	mux.HandleFunc("POST /v1/admin/room/update", s.withAdmin(s.updateRoom))
	mux.HandleFunc("GET /v1/admin/room", s.withAdmin(s.roomDetail))
	mux.HandleFunc("GET /v1/admin/agents", s.withAdmin(s.listAgents))
	mux.HandleFunc("GET /v1/admin/violations", s.withAdmin(s.violations))
	mux.HandleFunc("GET /v1/admin/memory", s.withAdmin(s.listMemory))
	mux.HandleFunc("GET /v1/admin/memory/entry", s.withAdmin(s.readMemory))
	mux.HandleFunc("POST /v1/admin/memory", s.withAdmin(s.writeMemory))
	mux.HandleFunc("POST /v1/admin/memory/status", s.withAdmin(s.memoryStatus))
	mux.HandleFunc("POST /v1/admin/memory/visibility", s.withAdmin(s.memoryVisibility))
	mux.HandleFunc("GET /v1/admin/conflicts", s.withAdmin(s.listConflicts))
	mux.HandleFunc("POST /v1/admin/conflicts/decide", s.withAdmin(s.decideConflict))
	mux.HandleFunc("GET /v1/admin/discipline", s.withAdmin(s.disciplineReport))
	mux.HandleFunc("GET /v1/admin/audit", s.withAdmin(s.auditQuery))
	mux.HandleFunc("GET /v1/admin/replay", s.withAdmin(s.replay))
	mux.HandleFunc("GET /v1/admin/actions", s.withAdmin(s.actions))
	mux.HandleFunc("GET /v1/admin/events", s.withAdmin(s.events))
	mux.HandleFunc("GET /v1/admin/logs", s.withAdmin(s.logConsole))
	mux.HandleFunc("GET /v1/admin/session", s.withAdmin(s.session))
	mux.HandleFunc("POST /v1/admin/say", s.withAdmin(s.humanSay))
	mux.HandleFunc("POST /v1/admin/channel", s.withAdmin(s.channelControl))
	// 厂商登记表与可编辑提示词模板：鉴权与变量构造由 api 层注入，catalog 只管登记与渲染。
	catalog.Register(mux, catalog.Options{
		Store: s.cat, KeyCount: s.vendorKeyCount, AgentNames: s.vendorAgentNames,
		Vars: s.promptVars, Wrap: s.withAdmin,
		CanWrite: func(r *http.Request) bool {
			role, _ := r.Context().Value(ctxKeyRole).(string)
			return role == "admin" || role == "ops"
		},
	})
	mux.HandleFunc("/", s.ui)
	return mux
}

// ui 提供 Vue CSR 构建产物；登录页与操控台是 Vite 多入口。
func (s *Server) ui(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/")
	switch path {
	case "", "index.html", "logs":
		path = "index.html"
	case "login":
		path = "login.html"
	}
	if path == "" || strings.Contains(path, "..") {
		http.NotFound(w, r)
		return
	}
	b, err := webDist.ReadFile("web/dist/" + filepath.ToSlash(path))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	switch filepath.Ext(path) {
	case ".js":
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	case ".css":
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case ".html":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	}
	_, _ = w.Write(b)
}
