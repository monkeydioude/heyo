package loadtest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/monkeydioude/heyo/pkg/rpc"
	"github.com/stretchr/testify/assert"
)

func watchInBackground(w *Witness, s *fakeStream) chan error {
	done := make(chan error, 1)
	go func() { done <- w.Watch(s) }()
	return done
}

func TestWitnessRecordsNumberedMessages(t *testing.T) {
	record := NewLedger(1, 64).NewRecord(0)
	w := NewWitness(record)
	s := newFakeStream(context.Background())
	done := watchInBackground(w, s)

	s.msgs <- &rpc.Message{MessageId: "probe"}
	s.msgs <- &rpc.Message{MessageId: "7"}
	s.msgs <- &rpc.Message{MessageId: "7"}
	duplicatedOne := func() bool { return record.Duplicates() == 1 }
	assert.Eventually(t, duplicatedOne, time.Second, time.Millisecond)
	w.Stop()
	s.fail <- errors.New("closed")

	assert.NoError(t, <-done, "a stopped witness ends quietly")
	assert.True(t, w.IsReady())
	assert.True(t, record.seen.Has(7))
	assert.Equal(t, uint64(1), record.Duplicates())
}

func TestWitnessIsNotReadyBeforeItsFirstMessage(t *testing.T) {
	assert.False(t, NewWitness(NewLedger(1, 64).NewRecord(0)).IsReady())
}

func TestWitnessDroppedByHeyoReturnsTheError(t *testing.T) {
	w := NewWitness(NewLedger(1, 64).NewRecord(0))
	s := newFakeStream(context.Background())
	done := watchInBackground(w, s)

	s.fail <- errors.New("connection reset")

	assert.EqualError(t, <-done, "connection reset")
}
