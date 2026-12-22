package client

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/monkeydioude/heyo/pkg/rpc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
)

// fakeStream plays back its messages, then ends like a closed connection.
type fakeStream struct {
	grpc.ClientStream
	mu       sync.Mutex
	messages []*rpc.Message
}

func (fs *fakeStream) RecvMsg(m any) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if len(fs.messages) == 0 {
		return io.EOF
	}
	proto.Merge(m.(*rpc.Message), fs.messages[0])
	fs.messages = fs.messages[1:]
	return nil
}

func (fs *fakeStream) Recv() (*rpc.Message, error) {
	msg := &rpc.Message{}
	return msg, fs.RecvMsg(msg)
}

func (fs *fakeStream) CloseSend() error { return nil }

// fakeBroker answers every subscription with a stream of the given messages
// and records who subscribed.
type fakeBroker struct {
	rpc.BrokerClient
	mu          sync.Mutex
	messages    []*rpc.Message
	subscribers []*rpc.Subscriber
}

func (fb *fakeBroker) Subscription(
	_ context.Context,
	in *rpc.Subscriber,
	_ ...grpc.CallOption,
) (grpc.ServerStreamingClient[rpc.Message], error) {
	fb.mu.Lock()
	defer fb.mu.Unlock()
	fb.subscribers = append(fb.subscribers, in)
	return &fakeStream{messages: append([]*rpc.Message(nil), fb.messages...)}, nil
}

func TestMain(m *testing.M) {
	// Listen logs every subscription: keep the test output readable.
	log.SetOutput(io.Discard)
	os.Exit(m.Run())
}

func streamCount(cl *Client, event string) int {
	cl.streamsMu.Lock()
	defer cl.streamsMu.Unlock()
	return len(cl.streams[event])
}

func TestListenSubscribesAndDeliversMessages(t *testing.T) {
	msg := &rpc.Message{Event: "orders", MessageId: "1"}
	broker := &fakeBroker{messages: []*rpc.Message{msg}}
	cl := New(context.Background(), broker)
	received := make(chan *rpc.Message, 1)

	require.NoError(t, cl.Listen("orders", func(m *rpc.Message) error {
		received <- m
		return nil
	}))

	select {
	case got := <-received:
		assert.Equal(t, msg.MessageId, got.MessageId)
	case <-time.After(time.Second):
		t.Fatal("message not delivered")
	}
	require.Len(t, broker.subscribers, 1)
	assert.Equal(t, "orders", broker.subscribers[0].Event)
	assert.Equal(t, cl.Uuid, broker.subscribers[0].ClientId)
	assert.Equal(t, 1, streamCount(&cl, "orders"))
}

// Several goroutines subscribing at once, as cmd/tools/cli_client does.
// Run with -race.
func TestConcurrentListen(t *testing.T) {
	const listeners = 20
	cl := New(context.Background(), &fakeBroker{})
	var wg sync.WaitGroup

	for i := range listeners {
		wg.Add(1)
		go func() {
			defer wg.Done()
			event := fmt.Sprintf("event-%d", i%5)
			assert.NoError(t, cl.Listen(event, func(*rpc.Message) error { return nil }))
		}()
	}
	wg.Wait()

	total := 0
	for i := range 5 {
		total += streamCount(&cl, fmt.Sprintf("event-%d", i))
	}
	assert.Equal(t, listeners, total)
}
