package loadtest

import (
	"context"
	"sync"
	"sync/atomic"
)

type churnSub struct {
	cancel  context.CancelFunc
	closing atomic.Bool
}

func (s *churnSub) close() {
	s.closing.Store(true)
	s.cancel()
}

type Pool struct {
	mu   sync.Mutex
	subs []*churnSub
}

func (p *Pool) Push(s *churnSub) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.subs = append(p.subs, s)
}

func (p *Pool) Pop() (*churnSub, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.subs) == 0 {
		return nil, false
	}
	s := p.subs[0]
	p.subs[0] = nil
	p.subs = p.subs[1:]
	return s, true
}

func (p *Pool) Len() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.subs)
}

func (p *Pool) CloseAll() {
	for s, ok := p.Pop(); ok; s, ok = p.Pop() {
		s.close()
	}
}
