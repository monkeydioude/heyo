package model

import (
	"testing"
	"time"

	"github.com/monkeydioude/heyo/pkg/rpc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func returnsWithin(t *testing.T, d time.Duration, fn func()) {
	t.Helper()
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		fn()
	}()
	select {
	case <-finished:
	case <-time.After(d):
		t.Fatalf("still blocked after %s", d)
	}
}

func fillBuffer(t *testing.T, cl *Client) {
	t.Helper()
	for len(cl.MessageChan) < cap(cl.MessageChan) {
		require.NoError(t, cl.Send(&rpc.Message{}))
	}
}

func waitUntilBlocked() { time.Sleep(50 * time.Millisecond) }

func newTestClient(event, uuid string) *Client {
	return NewClient(event, uuid, "test", time.Time{})
}

func TestClientSendQueuesMessage(t *testing.T) {
	cl := newTestClient("orders", "a")
	msg := &rpc.Message{MessageId: "1"}

	assert.NoError(t, cl.Send(msg))
	assert.Same(t, msg, <-cl.MessageChan)
}

func TestClientSendRejectsNilMessage(t *testing.T) {
	assert.ErrorIs(t, newTestClient("orders", "a").Send(nil), ErrNilParameter)
}

func TestClientSendAfterCloseReturnsGoneWithoutPanic(t *testing.T) {
	cl := newTestClient("orders", "a")
	cl.Close()

	assert.ErrorIs(t, cl.Send(&rpc.Message{}), ErrClientGone)
	assert.Equal(t, 0, len(cl.MessageChan))
}

func TestClientCloseUnblocksSendOnFullBuffer(t *testing.T) {
	cl := newTestClient("orders", "a")
	fillBuffer(t, cl)

	var err error
	sent := make(chan struct{})
	go func() {
		defer close(sent)
		err = cl.Send(&rpc.Message{})
	}()
	waitUntilBlocked()
	cl.Close()

	returnsWithin(t, time.Second, func() { <-sent })
	assert.ErrorIs(t, err, ErrClientGone)
}

func TestClientCloseTwiceDoesNotPanic(t *testing.T) {
	cl := newTestClient("orders", "a")
	cl.Close()
	assert.NotPanics(t, cl.Close)
}
