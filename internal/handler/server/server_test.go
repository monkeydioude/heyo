package server

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"sync"
	"testing"

	"github.com/monkeydioude/heyo/pkg/rpc"
	"google.golang.org/grpc"
)

// fakeStream stands in for a subscriber's gRPC stream: it accepts every
// message and ends when its context is cancelled, like a client hanging up.
type fakeStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (fs *fakeStream) Send(*rpc.Message) error { return nil }

func (fs *fakeStream) Context() context.Context { return fs.ctx }

func TestMain(m *testing.M) {
	// Subscription and Enqueue log every call: keep the test output readable.
	log.SetOutput(io.Discard)
	os.Exit(m.Run())
}

// subscribeAndLeave subscribes to event, then hangs up, again and again,
// like a service restarting its subscriptions.
func subscribeAndLeave(hs *HeyoServer, event string, id int, rounds int) {
	for round := range rounds {
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		sub := &rpc.Subscriber{Event: event, ClientId: fmt.Sprintf("client-%d-%d", id, round)}
		go func() {
			defer close(done)
			_ = hs.Subscription(sub, &fakeStream{ctx: ctx})
		}()
		cancel()
		<-done
	}
}

// publish enqueues messages to event, ignoring "unknown event" answers
// sent while nobody is subscribed yet.
func publish(hs *HeyoServer, event string, count int) {
	for i := range count {
		_, _ = hs.Enqueue(context.Background(), &rpc.Message{Event: event, MessageId: fmt.Sprint(i)})
	}
}

// Reproduces the 2026-12-13 crash: subscribers come and go while messages
// are published to their event. Run with -race.
func TestSubscribeUnsubscribeWhilePublishing(t *testing.T) {
	const event = "orders"
	hs := NewHeyoServer(context.Background())
	var wg sync.WaitGroup

	run := func(fn func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			fn()
		}()
	}
	for id := range 15 {
		run(func() { subscribeAndLeave(hs, event, id, 20) })
	}
	for range 4 {
		run(func() { publish(hs, event, 300) })
	}
	wg.Wait()

	if n := hs.clients.Len(event); n != 0 {
		t.Fatalf("every subscriber left, but %d are still registered", n)
	}
}
