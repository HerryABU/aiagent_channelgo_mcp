package message

import (
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// Metrics 提供首页所需的吞吐、背压与延迟指标。
type Metrics struct {
	delivered    atomic.Uint64
	dropped      atomic.Uint64
	backpressure atomic.Uint64
	paused       atomic.Uint64
	mu           sync.Mutex
	latencies    []int64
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
