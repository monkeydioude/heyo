package loadtest

import (
	"context"
	"io"
	"log"
	"os"
	"sync"
	"testing"

	"github.com/monkeydioude/heyo/pkg/rpc"
	"google.golang.org/grpc"
)

func TestMain(m *testing.M) {
	log.SetOutput(io.Discard) // heyo logs every message
	os.Exit(m.Run())
}

type fakeStream struct {
	grpc.ClientStream
	ctx  context.Context
	msgs chan *rpc.Message
	fail chan error
}

func newFakeStream(ctx context.Context) *fakeStream {
	return &fakeStream{ctx: ctx, msgs: make(chan *rpc.Message, 16), fail: make(chan error, 1)}
}

func (s *fakeStream) Recv() (*rpc.Message, error) {
	select {
	case msg := <-s.msgs:
		return msg, nil
	case err := <-s.fail:
		return nil, err
	case <-s.ctx.Done():
		return nil, s.ctx.Err()
	}
}

type fakeBroker struct {
	rpc.BrokerClient
	mu       sync.Mutex
	ack      *rpc.Ack
	err      error
	subErr   error
	hang     bool // never opens a subscription: waits for the caller to give up
	enqueued []*rpc.Message
	streams  []*fakeStream
}

func (b *fakeBroker) Enqueue(
	_ context.Context, in *rpc.Message, _ ...grpc.CallOption,
) (*rpc.Ack, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.enqueued = append(b.enqueued, in)
	return b.ack, b.err
}

func (b *fakeBroker) Subscription(
	ctx context.Context, _ *rpc.Subscriber, _ ...grpc.CallOption,
) (grpc.ServerStreamingClient[rpc.Message], error) {
	if b.hang {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.subErr != nil {
		return nil, b.subErr
	}
	s := newFakeStream(ctx)
	b.streams = append(b.streams, s)
	return s, nil
}

func (b *fakeBroker) lastStream() *fakeStream {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.streams[len(b.streams)-1]
}
