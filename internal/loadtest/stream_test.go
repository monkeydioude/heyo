package loadtest

import (
	"context"
	"testing"
	"time"

	"github.com/monkeydioude/heyo/pkg/rpc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpenStreamGivesUpWhenHeyoNeverOpensIt(t *testing.T) {
	broker := &fakeBroker{hang: true}
	start := time.Now()

	_, _, err := openStream(context.Background(), broker, &rpc.Subscriber{}, 50*time.Millisecond)

	require.ErrorIs(t, err, ErrSubscribeTimeout)
	assert.Less(t, time.Since(start), time.Second)
}

func TestOpenStreamOutlivesTheTimeout(t *testing.T) {
	broker := &fakeBroker{}

	_, cancel, err := openStream(context.Background(), broker, &rpc.Subscriber{}, 10*time.Millisecond)
	require.NoError(t, err)
	time.Sleep(50 * time.Millisecond)

	stream := broker.lastStream()
	assert.NoError(t, stream.ctx.Err(), "the timeout bounds the opening, not the stream")
	cancel()
	assert.Error(t, stream.ctx.Err(), "cancel ends the stream")
}
