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
	mu         sync.Mutex
	subs       []*churnSub
	owedCloses int
}

func (p *Pool) Push(s *churnSub) {
	if !p.keep(s) {
		s.close()
	}
}

func (p *Pool) keep(s *churnSub) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.owedCloses > 0 {
		p.owedCloses--
		return false
	}
	p.subs = append(p.subs, s)
	return true
}

func (p *Pool) CloseOldest() {
	if s, ok := p.popOrOwe(); ok {
		s.close()
	}
}

func (p *Pool) SkipClose() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.owedCloses--
}

func (p *Pool) popOrOwe() (*churnSub, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.owedCloses < 0 || len(p.subs) == 0 {
		p.owedCloses++
		return nil, false
	}
	return p.pop()
}

func (p *Pool) Pop() (*churnSub, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.pop()
}

func (p *Pool) pop() (*churnSub, bool) {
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
