package api

import (
	"aiagent_channelgo_mcp/internal/audit"
	"aiagent_channelgo_mcp/internal/config"
	"aiagent_channelgo_mcp/internal/hints"
	"aiagent_channelgo_mcp/internal/identity"
	"aiagent_channelgo_mcp/internal/memory"
	"aiagent_channelgo_mcp/internal/message"
	"aiagent_channelgo_mcp/internal/project"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

type ctxKey int

const (
	ctxKeyRecord ctxKey = iota
	ctxKeyProject
	ctxKeyTriple
	ctxKeySwitch
	ctxKeyBody
	ctxKeyTrace
	ctxKeyRole
	ctxKeyOperator
)

// Server 聚合总线各能力，仅通过 HTTP 对外暴露。
type Server struct {
	cfg      config.Config
	keys     *identity.Registry
	hints    *hints.Store
	store    *message.Store
	bus      *message.Bus
	mem      *memory.Store
	audit    *audit.Store
	roles    map[string]string
	buckets  map[string]*bucket
	bucketMu sync.Mutex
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
	hs, err := hints.Load(cfg.HintsDir)
	if err != nil {
		return nil, err
	}
	store, err := message.NewStore(cfg.Abs("messages"))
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
	return &Server{
		cfg: cfg, keys: keys, hints: hs, store: store, bus: message.NewBus(store, cfg.QueueSize),
		mem: mem, audit: aud, buckets: map[string]*bucket{},
		roles: map[string]string{
			cfg.AdminToken: "admin", "channelgo-ops": "ops", "channelgo-readonly": "readonly",
		},
	}, nil
}

// KeyRecords 返回 key 签发记录快照，供启动横幅展示项目列表。
func (s *Server) KeyRecords() []identity.KeyRecord { return s.keys.List() }

// Handler 注册全部路由；Agent 路径与管理路径共用同一端口。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/hello", s.withAgent(s.hello))
	mux.HandleFunc("POST /v1/messages/send", s.withAgent(s.send))
	mux.HandleFunc("POST /v1/messages/pull", s.withAgent(s.pull))
	mux.HandleFunc("GET /v1/messages/subscribe", s.withAgent(s.subscribe))
	mux.HandleFunc("POST /v1/agents/subscribe", s.withAgent(s.agentSubscribe))
	mux.HandleFunc("POST /v1/admin/login", s.login)
	mux.HandleFunc("GET /v1/admin/summary", s.withAdmin(s.summary))
	mux.HandleFunc("GET /v1/admin/projects", s.withAdmin(s.projects))
	mux.HandleFunc("GET /v1/admin/keys", s.withAdmin(s.listKeys))
	mux.HandleFunc("POST /v1/admin/keys", s.withAdmin(s.issueKey))
	mux.HandleFunc("POST /v1/admin/key/status", s.withAdmin(s.changeKeyStatus))
	mux.HandleFunc("POST /v1/admin/key/rotate", s.withAdmin(s.rotateKey))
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
	mux.HandleFunc("GET /v1/admin/session", s.withAdmin(s.session))
	mux.HandleFunc("POST /v1/admin/say", s.withAdmin(s.humanSay))
	mux.HandleFunc("POST /v1/admin/channel", s.withAdmin(s.channelControl))
	mux.HandleFunc("/", s.ui)
	return mux
}

func (s *Server) withAgent(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		trace := newTrace()
		sw := hints.ParseSwitch(r.Header)
		body := readBody(r)
		rec, err := s.keys.Authenticate(r.Header)
		if err != nil {
			s.reject(w, r, trace, sw, err)
			return
		}
		pid, err := project.Resolve(rec, r.Header.Get("X-Project-Id"), bodyProject(body))
		if err != nil {
			s.reject(w, r, trace, sw, err)
			return
		}
		if err := s.allow(rec.ID, rec.RatePerSec); err != nil {
			s.reject(w, r, trace, sw, err)
			return
		}
		s.bus.Register(rec.AgentName, rec.Domain)
		ctx := context.WithValue(r.Context(), ctxKeyRecord, rec)
		ctx = context.WithValue(ctx, ctxKeyProject, pid)
		ctx = context.WithValue(ctx, ctxKeyTriple, recIdentity(rec))
		ctx = context.WithValue(ctx, ctxKeySwitch, sw)
		ctx = context.WithValue(ctx, ctxKeyBody, body)
		ctx = context.WithValue(ctx, ctxKeyTrace, trace)
		next(w, r.WithContext(ctx))
	}
}

func (s *Server) withAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		trace := newTrace()
		token := identity.Bearer(r.Header)
		role := s.roles[token]
		if role == "" {
			bad(w, trace, http.StatusUnauthorized, "ADMIN_UNAUTHORIZED", "管理端凭证无效", nil)
			return
		}
		ctx := context.WithValue(r.Context(), ctxKeyRole, role)
		ctx = context.WithValue(ctx, ctxKeyOperator, "admin:"+role)
		ctx = context.WithValue(ctx, ctxKeyTrace, trace)
		ctx = context.WithValue(ctx, ctxKeyBody, readBody(r))
		next(w, r.WithContext(ctx))
	}
}

func (s *Server) allow(keyID string, rate int) error {
	if rate < 1 {
		return nil
	}
	s.bucketMu.Lock()
	defer s.bucketMu.Unlock()
	b := s.buckets[keyID]
	now := time.Now()
	if b == nil || now.Sub(b.last) >= time.Second {
		b = &bucket{tokens: rate, last: now}
		s.buckets[keyID] = b
	}
	if b.tokens <= 0 {
		return &identity.Error{Code: "RATE_LIMITED", Message: "超过 key 速率上限"}
	}
	b.tokens--
	return nil
}

func (s *Server) reject(w http.ResponseWriter, r *http.Request, trace string, sw hints.Switch, err error) {
	code := codeOf(err)
	actor, _ := identity.FromHeaders(r.Header)
	if actor.VendorID == "" {
		actor.VendorID = "unknown"
	}
	if actor.AgentName == "" {
		actor.AgentName = "unknown"
	}
	if actor.KeyID == "" {
		actor.KeyID = "unknown"
	}
	_ = s.audit.Violation(audit.Violation{
		Record: audit.Record{ProjectID: r.Header.Get("X-Project-Id"), Action: "reject:" + code, Actor: actor, TraceID: trace, SourceIP: remoteIP(r)},
		Kind:   "REQUEST_REJECTED", Code: code,
	})
	s.hints.RecordBlock()
	h := s.hints.WithError(map[string]string{}, code)
	bad(w, trace, statusOf(code), code, err.Error(), map[string]any{
		"hints": h, "hints_version": s.hints.Version(),
	})
}

func recIdentity(rec *identity.KeyRecord) identity.Triple {
	return identity.Triple{VendorID: rec.VendorID, AgentName: rec.AgentName, KeyID: rec.ID}
}

func readBody(r *http.Request) []byte {
	if r.Body == nil {
		return nil
	}
	b, _ := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	r.Body = io.NopCloser(strings.NewReader(string(b)))
	return b
}

func bodyBytes(r *http.Request) []byte {
	v, _ := r.Context().Value(ctxKeyBody).([]byte)
	return v
}

func bodyProject(body []byte) string {
	var v struct {
		ProjectID string `json:"project_id"`
	}
	_ = json.Unmarshal(body, &v)
	return v.ProjectID
}

func remoteIP(r *http.Request) string {
	host, _, found := strings.Cut(r.RemoteAddr, ":")
	if !found {
		return r.RemoteAddr
	}
	return host
}

func newTrace() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return time.Now().UTC().Format("20060102150405")
	}
	return hex.EncodeToString(b)
}

func requireRole(w http.ResponseWriter, r *http.Request, allowed ...string) bool {
	role, _ := r.Context().Value(ctxKeyRole).(string)
	for _, a := range allowed {
		if role == a {
			return true
		}
	}
	trace, _ := r.Context().Value(ctxKeyTrace).(string)
	bad(w, trace, http.StatusForbidden, "ROLE_FORBIDDEN", "当前角色无权执行该操作，需要 "+strings.Join(allowed, "/"), nil)
	return false
}

func requireConfirm(r *http.Request) bool {
	var v struct {
		Confirm bool `json:"confirm"`
	}
	_ = json.Unmarshal(bodyBytes(r), &v)
	return v.Confirm
}
