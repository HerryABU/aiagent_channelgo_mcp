package project

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

// ChangeTicket 是一次项目变更的前置票据，防止无检查的连续修改与重复设置。
type ChangeTicket struct {
	ID         string `json:"ticket_id"`
	Action     string `json:"action"`
	Identifier string `json:"identifier"`
	Digest     string `json:"digest"`
	Major      bool   `json:"major"`
	IssuedAt   string `json:"issued_at"`
	ExpiresAt  string `json:"expires_at"`
	Used       bool   `json:"used,omitempty"`
}

// TicketStore 保存短期、一次性变更票据。
type TicketStore struct {
	mu      sync.Mutex
	tickets map[string]*ChangeTicket
}

// NewTicketStore 创建票据仓。
func NewTicketStore() *TicketStore { return &TicketStore{tickets: map[string]*ChangeTicket{}} }

// Issue 签发票据，默认 5 分钟有效。
func (s *TicketStore) Issue(action, identifier, digest string, major bool) *ChangeTicket {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	t := &ChangeTicket{
		ID: "CT-" + hex.EncodeToString(b), Action: action, Identifier: identifier,
		Digest: digest, Major: major, IssuedAt: now.Format(time.RFC3339),
		ExpiresAt: now.Add(5 * time.Minute).Format(time.RFC3339),
	}
	s.tickets[t.ID] = t
	return t
}

// Consume 校验并一次性消费票据。
func (s *TicketStore) Consume(id, action, identifier, digest string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := s.tickets[id]
	if t == nil {
		return &Error{"CHANGE_TICKET_INVALID", "变更票据不存在"}
	}
	if t.Used {
		return &Error{"CHANGE_TICKET_USED", "变更票据已使用，禁止重复设置"}
	}
	if time.Now().UTC().Format(time.RFC3339) > t.ExpiresAt {
		return &Error{"CHANGE_TICKET_EXPIRED", "变更票据已过期，请重新检查"}
	}
	if t.Action != action || t.Identifier != identifier || t.Digest != digest {
		return &Error{"CHANGE_TICKET_MISMATCH", "变更内容与前置检查不一致"}
	}
	t.Used = true
	return nil
}
