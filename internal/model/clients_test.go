package model

import (
	"testing"
	"time"

	"github.com/monkeydioude/heyo/pkg/rpc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestICanAddAndRemoveClients(t *testing.T) {
	clients := NewClients()
	cl1_1 := Client{
		Event:        "event1",
		Uuid:         "uuid1",
		SubscribedAt: time.Time{},
	}
	cl2_2 := Client{
		Event:        "event2",
		Uuid:         "uuid2",
		SubscribedAt: time.Time{},
	}
	assert.NoError(t, clients.Add(&cl1_1))
	assert.NoError(t, clients.Add(&cl2_2))
	assert.Equal(t, &cl1_1, clients.byEvent["event1"][0])
	assert.Equal(t, &cl2_2, clients.byEvent["event2"][0])
	assert.NoError(t, clients.Remove(&cl1_1))
	assert.Equal(t, 0, len(clients.byEvent["event1"]))
	cl1_3 := Client{
		Event:        "event1",
		Uuid:         "uuid3",
		SubscribedAt: time.Time{},
	}
	// removing all of the same event, then add again
	assert.NoError(t, clients.Add(&cl1_3))
	assert.Equal(t, &cl1_3, clients.byEvent["event1"][0])
	cl2_4 := Client{
		Event:        "event2",
		Uuid:         "uuid4",
		SubscribedAt: time.Time{},
	}
	assert.NoError(t, clients.Add(&cl2_4))
	assert.Equal(t, 2, len(clients.byEvent["event2"]))
	assert.NoError(t, clients.Remove(&cl1_3))
	// trying out of bound test
	assert.NoError(t, clients.Remove(&cl1_3))
	assert.Equal(t, 0, len(clients.byEvent["event1"]))
	assert.NoError(t, clients.Remove(&cl2_2))
	assert.NoError(t, clients.Remove(&cl2_4))
	assert.Equal(t, 0, len(clients.byEvent["event2"]))
	// trying out of bound tests
	assert.NoError(t, clients.Remove(&cl2_2))
	assert.NoError(t, clients.Remove(&cl2_4))
	assert.Equal(t, 0, len(clients.byEvent["event2"]))
}

func TestClientsNilParamsAndRemoveOnNonExistingEvent(t *testing.T) {
	clients := NewClients()
	assert.ErrorIs(t, clients.Add(nil), ErrCouldNotAddClient)
	assert.ErrorIs(t, clients.Add(nil), ErrNilParameter)
	assert.ErrorIs(t, clients.Remove(nil), ErrCouldNotRemoveClient)
	assert.ErrorIs(t, clients.Remove(nil), ErrNilParameter)
	cl1_1 := Client{
		Event:        "event_doesnt_exist",
		Uuid:         "uuid1",
		SubscribedAt: time.Time{},
	}
	assert.NoError(t, clients.Remove(&cl1_1))
	assert.NoError(t, clients.Remove(&Client{}))
}

func TestClientsSendDeliversOnceToEachSubscriber(t *testing.T) {
	clients := NewClients()
	subscribers := []*Client{newTestClient("orders", "a"), newTestClient("orders", "b"), newTestClient("orders", "c")}
	other := newTestClient("users", "d")
	for _, cl := range append(subscribers, other) {
		require.NoError(t, clients.Add(cl))
	}

	msg := &rpc.Message{Event: "orders", MessageId: "1"}
	require.NoError(t, clients.Send(msg))

	for _, cl := range subscribers {
		require.Equal(t, 1, len(cl.MessageChan), "subscriber %s", cl.Uuid)
		assert.Same(t, msg, <-cl.MessageChan)
	}
	assert.Equal(t, 0, len(other.MessageChan))
}

func TestClientsSendToUnknownEvent(t *testing.T) {
	err := NewClients().Send(&rpc.Message{Event: "nobody"})
	assert.ErrorIs(t, err, ErrTryReachingUnknownEvent)
}

func TestClientsSendCarriesOnWhenFullClientLeaves(t *testing.T) {
	clients := NewClients()
	stuck, alive := newTestClient("orders", "stuck"), newTestClient("orders", "alive")
	require.NoError(t, clients.Add(stuck))
	require.NoError(t, clients.Add(alive))
	fillBuffer(t, stuck)

	sent := make(chan struct{})
	go func() {
		defer close(sent)
		_ = clients.Send(&rpc.Message{Event: "orders"})
	}()
	// The stuck client leaves while Send waits for room in its buffer.
	waitUntilBlocked()
	require.NoError(t, clients.Remove(stuck))
	stuck.Close()

	returnsWithin(t, time.Second, func() { <-sent })
	assert.Equal(t, 1, len(alive.MessageChan))
	returnsWithin(t, time.Second, func() {
		assert.NoError(t, clients.Send(&rpc.Message{Event: "orders"}))
	})
	assert.Equal(t, 2, len(alive.MessageChan))
}

func TestClientsSnapshotIsNotShiftedByRemove(t *testing.T) {
	clients := NewClients()
	a, b, c := newTestClient("orders", "a"), newTestClient("orders", "b"), newTestClient("orders", "c")
	for _, cl := range []*Client{a, b, c} {
		require.NoError(t, clients.Add(cl))
	}

	snap, ok := clients.snapshot("orders")
	require.True(t, ok)
	require.NoError(t, clients.Remove(a))

	assert.Equal(t, []*Client{a, b, c}, snap)
	assert.Equal(t, 2, clients.Len("orders"))
}
