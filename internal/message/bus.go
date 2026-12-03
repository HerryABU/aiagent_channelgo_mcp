package message

import (
	"sort"
	"sync"
)

type agentQueue struct {
	ch     chan *Envelope
	domain string
}

// Bus 管理每 agent 独立队列、主题订阅与实时观察者；不承载业务语义。
type Bus struct {
	mu        sync.RWMutex
	store     *Store
	queues    map[string]*agentQueue
	topics    map[string]map[string]bool
	observers map[string]map[chan *Envelope]bool
	paused    map[string]bool
	queueSize int
	metrics   Metrics
}

// NewBus 创建消息总线。
func NewBus(store *Store, queueSize int) *Bus {
	if queueSize < 1 {
		queueSize = 256
	}
	return &Bus{
		store: store, queues: map[string]*agentQueue{}, topics: map[string]map[string]bool{},
		observers: map[string]map[chan *Envelope]bool{}, paused: map[string]bool{}, queueSize: queueSize,
	}
}

// Register 为 agent 建立独立输入队列；重复注册沿用原队列。
func (b *Bus) Register(agent, domain string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, ok := b.queues[agent]; ok {
		b.queues[agent].domain = domain
		return
	}
	b.queues[agent] = &agentQueue{ch: make(chan *Envelope, b.queueSize), domain: domain}
}

// Unregister 在 key 吊销或断连时移除 agent 队列。
func (b *Bus) Unregister(agent string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.queues, agent)
	delete(b.paused, agent)
	for _, subs := range b.topics {
		delete(subs, agent)
	}
}

// SubscribeTopic 登记主题订阅者。
func (b *Bus) SubscribeTopic(agent, topic string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.topics[topic] == nil {
		b.topics[topic] = map[string]bool{}
	}
	b.topics[topic][agent] = true
}

// SetPaused 暂停或恢复单个通道投递。
func (b *Bus) SetPaused(agent string, paused bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.paused[agent] = paused
}

// Deliver 归档并投递消息，返回实际生效的投递配置与可见范围。
func (b *Bus) Deliver(env *Envelope, idemKey string) (*Envelope, error) {
	b.mu.RLock()
	recipients := b.recipients(env)
	domainAgents := b.domainAgents(env.Domain)
	b.mu.RUnlock()

	seen := map[string]bool{}
	visible := append([]string{}, recipients...)
	for _, a := range domainAgents {
		if !seen[a] {
			seen[a] = true
			visible = append(visible, a)
		}
	}
	if env.Visibility == "private" {
		visible = recipients
	}
	env.VisibleTo = unique(visible)

	saved, err := b.store.Append(env, idemKey)
	if err != nil {
		return nil, err
	}
	b.recordLatency(saved)
	b.mu.RLock()
	for _, agent := range recipients {
		q := b.queues[agent]
		if q == nil || b.paused[agent] {
			b.metrics.paused.Add(1)
			continue
		}
		select {
		case q.ch <- saved:
			b.metrics.delivered.Add(1)
		default:
			b.metrics.dropped.Add(1)
			b.metrics.backpressure.Add(1)
			_ = b.store.DeadLetter(saved.ProjectID, saved, "queue_full:"+agent)
		}
	}
	observers := b.observers[observerKey(saved.ProjectID, saved.Domain)]
	for ch := range observers {
		select {
		case ch <- saved:
		default:
		}
	}
	b.mu.RUnlock()
	return saved, nil
}

func (b *Bus) recipients(env *Envelope) []string {
	var out []string
	switch env.Delivery.Scope {
	case "domain":
		out = b.domainAgents(env.Domain)
	case "topic":
		for agent := range b.topics[env.Delivery.Target.Topic] {
			out = append(out, agent)
		}
	case "agents":
		out = append(out, env.Delivery.Target.Agents...)
	}
	if env.Delivery.Mode == "direct" {
		out = nil
		if env.Delivery.Target.Agent != "" {
			out = append(out, env.Delivery.Target.Agent)
		}
		out = append(out, env.Delivery.Target.Agents...)
	}
	return unique(out)
}

func (b *Bus) domainAgents(domain string) []string {
	var out []string
	for agent, q := range b.queues {
		if q.domain == domain {
			out = append(out, agent)
		}
	}
	sort.Strings(out)
	return out
}

// AgentNames 返回已注册 agent 列表，供管理端展示。
func (b *Bus) AgentNames() []string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	out := make([]string, 0, len(b.queues))
	for name := range b.queues {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// IsPaused 返回通道暂停状态。
func (b *Bus) IsPaused(agent string) bool {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.paused[agent]
}

func unique(in []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, v := range in {
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}
