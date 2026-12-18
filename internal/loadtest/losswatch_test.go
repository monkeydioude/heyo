package loadtest

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func publish(l *Ledger, n int) {
	for range n {
		seq, _ := l.Next()
		l.Ack(seq)
	}
}

func TestLossWatchWaitsGraceSecondsBeforeChecking(t *testing.T) {
	l := NewLedger(1, 1024)
	r := l.NewRecord(0)
	w := NewLossWatch(l, []*Record{r}, 2)

	publish(l, 10)
	assert.Zero(t, w.Tick()) // second 1: messages 0-9 are too recent
	publish(l, 10)
	assert.Zero(t, w.Tick()) // second 2: still too recent
	assert.Equal(t, uint64(10), w.Tick(), "second 3: 0-9 are due and missing")
	assert.Equal(t, uint64(10), w.Tick(), "second 4: 10-19 are due and missing")
	assert.Zero(t, w.Tick(), "nothing new to check")
}

func TestLossWatchFinalChecksEverything(t *testing.T) {
	l := NewLedger(1, 1024)
	r := l.NewRecord(0)
	w := NewLossWatch(l, []*Record{r}, 5)
	publish(l, 4)
	r.Receive(0)
	r.Receive(1)
	r.Receive(1)

	assert.Equal(t, uint64(2), w.Final())
	assert.Equal(t, uint64(1), w.Duplicates())
}

func TestLossWatchFindsNothingWhenAllReceived(t *testing.T) {
	l := NewLedger(1, 1024)
	r := l.NewRecord(0)
	w := NewLossWatch(l, []*Record{r}, 1)
	publish(l, 3)
	for seq := range uint64(3) {
		r.Receive(seq)
	}

	w.Tick()
	assert.Zero(t, w.Tick())
	assert.Zero(t, w.Final())
}
