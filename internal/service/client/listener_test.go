package client

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/monkeydioude/heyo/pkg/rpc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func streamOf(ids ...string) *fakeStream {
	fs := &fakeStream{}
	for _, id := range ids {
		fs.messages = append(fs.messages, &rpc.Message{MessageId: id})
	}
	return fs
}

func TestListenerStopsOnFatalCallbackError(t *testing.T) {
	fatal := func(*rpc.Message) error { return ErrListenFatalErr }

	err := Listener(streamOf("1", "2"), fatal, &sync.Mutex{})

	assert.ErrorIs(t, err, ErrListenFatalErr)
}

func TestListenerKeepsListeningAfterNonFatalError(t *testing.T) {
	var seen []string
	failing := func(m *rpc.Message) error {
		seen = append(seen, m.MessageId)
		return errors.New("not fatal")
	}

	err := Listener(streamOf("1", "2"), failing, &sync.Mutex{})

	assert.ErrorIs(t, err, ErrMessageReception, "ends only when the stream ends")
	assert.Equal(t, []string{"1", "2"}, seen)
}

// Listeners of one client share its mutex: a fatal error in one of them
// must not leave the mutex locked for the others.
func TestFatalErrorReleasesSharedMutex(t *testing.T) {
	shared := &sync.Mutex{}
	fatal := func(*rpc.Message) error { return ErrListenFatalErr }
	require.ErrorIs(t, Listener(streamOf("1"), fatal, shared), ErrListenFatalErr)

	received := make(chan string, 1)
	go func() {
		_ = Listener(streamOf("2"), func(m *rpc.Message) error {
			received <- m.MessageId
			return nil
		}, shared)
	}()

	select {
	case id := <-received:
		assert.Equal(t, "2", id)
	case <-time.After(time.Second):
		t.Fatal("second listener is blocked: the fatal error kept the mutex locked")
	}
}
