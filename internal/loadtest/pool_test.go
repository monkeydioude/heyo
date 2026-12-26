package loadtest

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newSub() (*churnSub, context.Context) {
	ctx, cancel := context.WithCancel(context.Background())
	return &churnSub{cancel: cancel}, ctx
}

func TestPoolPopsTheOldestFirst(t *testing.T) {
	var p Pool
	first, _ := newSub()
	second, _ := newSub()
	p.Push(first)
	p.Push(second)

	got, ok := p.Pop()

	require.True(t, ok)
	assert.Same(t, first, got)
	assert.Equal(t, 1, p.Len())
}

func TestPopOnEmptyPool(t *testing.T) {
	var p Pool

	_, ok := p.Pop()

	assert.False(t, ok)
}

func TestPoolSizeHoldsUnderConcurrentPushesAndCloses(t *testing.T) {
	var p Pool
	const kept, rounds = 10, 1000
	for range kept {
		sub, _ := newSub()
		p.Push(sub)
	}

	var wg sync.WaitGroup
	wg.Add(2 * rounds)
	for range rounds {
		go func() {
			defer wg.Done()
			p.CloseOldest()
		}()
		go func() {
			defer wg.Done()
			sub, _ := newSub()
			p.Push(sub)
		}()
	}
	wg.Wait()

	assert.Equal(t, kept, p.Len())
}

func TestCloseAllEndsEverySubscription(t *testing.T) {
	var p Pool
	sub, ctx := newSub()
	p.Push(sub)

	p.CloseAll()

	assert.Error(t, ctx.Err())
	assert.True(t, sub.closing.Load())
	assert.Zero(t, p.Len())
}
