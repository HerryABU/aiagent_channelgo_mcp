package api

import (
	"aiagent_channelgo_mcp/internal/audit"
	"aiagent_channelgo_mcp/internal/hints"
	"aiagent_channelgo_mcp/internal/identity"
	"aiagent_channelgo_mcp/internal/project"
	"context"
	"net/http"
	"time"
)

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
		p, oldUsed, err := project.Resolve(rec, s.projectReg, r.Header.Get("X-Project-Id"), bodyProject(body))
		if err != nil {
			s.reject(w, r, trace, sw, err)
			return
		}
		pid := p.Folder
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
		ctx = context.WithValue(ctx, ctxKeyProjectInfo, p)
		ctx = context.WithValue(ctx, ctxKeyOldProject, oldUsed)
		next(w, r.WithContext(ctx))
	}
}

func (s *Server) withAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		trace := newTrace()
		role := s.roles[identity.Bearer(r.Header)]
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
