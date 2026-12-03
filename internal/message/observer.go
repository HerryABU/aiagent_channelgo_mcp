package message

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

func observerKey(projectID, domain string) string { return projectID + "|" + domain }
