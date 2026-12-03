package hints

import "sync/atomic"

// Stats 分别统计提示命中与阻断（拒收）次数，供管理端提示词页展示。
type Stats struct {
	hitTotal    atomic.Uint64
	blockTotal  atomic.Uint64
	disabled    atomic.Uint64
}

func newStats() *Stats { return &Stats{} }

func (s *Stats) hit(string)      { s.hitTotal.Add(1) }
func (s *Stats) Blocked()        { s.blockTotal.Add(1) }
func (s *Stats) Disabled()       { s.disabled.Add(1) }

// Snapshot 返回统计快照。
func (s *Stats) Snapshot() map[string]uint64 {
	return map[string]uint64{
		"hit": s.hitTotal.Load(),
		"blocked": s.blockTotal.Load(),
		"disabled": s.disabled.Load(),
	}
}

// Stats 返回提示词统计快照。
func (s *Store) Stats() map[string]uint64 { return s.stats.Snapshot() }

// RecordBlock 记录一次阻断；错误提示仍会随响应下发。
func (s *Store) RecordBlock() { s.stats.Blocked() }

// RecordDisabled 记录一次显式关闭提示词的请求。
func (s *Store) RecordDisabled(sw Switch) {
	if !sw.Enabled || len(sw.OffScenes()) > 0 {
		s.stats.Disabled()
	}
}
