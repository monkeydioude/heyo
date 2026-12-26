package loadtest

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBitsetSetTellsWhenAlreadyIn(t *testing.T) {
	b := NewBitset(100)

	assert.False(t, b.Set(70))
	assert.True(t, b.Set(70))
	assert.True(t, b.Has(70))
	assert.False(t, b.Has(71))
}

func TestBitsetIgnoresNumbersOutOfRange(t *testing.T) {
	b := NewBitset(64)

	assert.False(t, b.Set(64))
	assert.False(t, b.Has(64))
}

func TestBitsetConcurrentSetsAreAllKept(t *testing.T) {
	b := NewBitset(10_000)
	var wg sync.WaitGroup
	for g := range uint64(8) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := g; n < 10_000; n += 8 {
				b.Set(n)
			}
		}()
	}
	wg.Wait()

	for n := range uint64(10_000) {
		assert.True(t, b.Has(n), n)
	}
}
