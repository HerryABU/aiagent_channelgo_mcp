package message

import (
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

type agentQueue struct {
	ch     chan *Envelope
	domain string
}

// Metrics 提供首页所需的吞吐、背压与延迟指标。
type Metrics struct {
	delivered    atomic.Uint64
	dropped      atomic.Uint64
	backpressure atomic.Uint64
	paused       atomic.Uint64
	mu           sync.Mutex
	latencies    []int64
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

// Subscribe 创建实时观察者通道（SSE 使用），返回退订函数。
func (b *Bus) Subscribe(projectID, domain string) (<-chan *Envelope, func()) {
	ch := make(chan *Envelope, 64)
	key := observerKey(projectID, domain)
	b.mu.Lock()
	if b.observers[key] == nil {
		b.observers[key] = map[chan *Envelope]bool{}
	}
	b.observers[key][ch] = true
	b.mu.Unlock()
	return ch, func() {
		b.mu.Lock()
		delete(b.observers[key], ch)
		close(ch)
		b.mu.Unlock()
	}
}

// Drain 非阻塞读取某个 agent 的队列，供 pull 的实时旁路使用。
func (b *Bus) Drain(agent string, max int) []*Envelope {
	b.mu.RLock()
	q := b.queues[agent]
	b.mu.RUnlock()
	if q == nil {
		return nil
	}
	out := []*Envelope{}
	for len(out) < max {
		select {
		case e := <-q.ch:
			out = append(out, e)
		default:
			return out
		}
	}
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

// Stats 返回指标快照。
func (b *Bus) Stats() map[string]any {
	b.mu.RLock()
	depth := 0
	for _, q := range b.queues {
		depth += len(q.ch)
	}
	b.mu.RUnlock()
	b.metrics.mu.Lock()
	lat := append([]int64{}, b.metrics.latencies...)
	b.metrics.mu.Unlock()
	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	return map[string]any{
		"delivered": b.metrics.delivered.Load(), "dropped": b.metrics.dropped.Load(),
		"backpressure": b.metrics.backpressure.Load(), "paused": b.metrics.paused.Load(),
		"queue_depth": depth, "p50_ms": percentile(lat, 50), "p99_ms": percentile(lat, 99),
	}
}

func (b *Bus) recordLatency(env *Envelope) {
	ts, err := time.Parse(time.RFC3339, env.TS)
	if err != nil {
		return
	}
	ms := time.Since(ts).Milliseconds()
	if ms < 0 {
		ms = 0
	}
	b.metrics.mu.Lock()
	b.metrics.latencies = append(b.metrics.latencies, ms)
	if len(b.metrics.latencies) > 2000 {
		b.metrics.latencies = b.metrics.latencies[len(b.metrics.latencies)-2000:]
	}
	b.metrics.mu.Unlock()
}

func observerKey(projectID, domain string) string { return projectID + "|" + domain }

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

func percentile(sorted []int64, p int) int64 {
	if len(sorted) == 0 {
		return 0
	}
	idx := (len(sorted) * p) / 100
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}
