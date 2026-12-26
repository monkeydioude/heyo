package loadtest

import (
	"bytes"
	"context"
	"errors"
	"net"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/monkeydioude/heyo/internal/handler/server"
	"github.com/monkeydioude/heyo/internal/service/runtimestats"
	"github.com/monkeydioude/heyo/pkg/rpc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

func startHeyo(t *testing.T) rpc.BrokerClient {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	srv := grpc.NewServer()
	rpc.RegisterBrokerServer(srv, server.NewHeyoServer(ctx))
	go srv.Serve(lis)
	plainText := grpc.WithTransportCredentials(insecure.NewCredentials())
	conn, err := grpc.NewClient(lis.Addr().String(), plainText)
	require.NoError(t, err)
	t.Cleanup(func() {
		conn.Close()
		cancel()
		srv.Stop()
	})
	return rpc.NewBrokerClient(conn)
}

type fakeProbe struct {
	healthy func() error
	stats   func() runtimestats.Snapshot
}

func (p fakeProbe) Healthy(context.Context) error {
	if p.healthy == nil {
		return nil
	}
	return p.healthy()
}

func (p fakeProbe) Stats(context.Context) (runtimestats.Snapshot, error) {
	if p.stats == nil {
		return runtimestats.Read(), nil
	}
	return p.stats(), nil
}

func quickConfig(t *testing.T) Config {
	cfg := DefaultConfig()
	cfg.RunID = t.Name()
	cfg.Rate = 400
	cfg.Duration = 2 * time.Second
	cfg.Topics = 3
	cfg.Subscribers = 20
	cfg.Workers = 32
	cfg.CallTimeout = time.Second
	cfg.LossGrace = 2 * time.Second
	cfg.Limits.LeakWait = 5 * time.Second
	return cfg
}

func runAgainst(cfg Config, broker rpc.BrokerClient, probe Probe) (error, string) {
	var out bytes.Buffer
	deps := Deps{
		Brokers: []rpc.BrokerClient{broker},
		Probe:   probe,
		Out:     &out,
	}
	err := Run(context.Background(), cfg, deps)
	return err, out.String()
}

func TestRunPassesOnAHealthyHeyo(t *testing.T) {
	err, out := runAgainst(quickConfig(t), startHeyo(t), fakeProbe{})

	require.NoError(t, err, out)
	assert.Contains(t, out, "PASS")
	assert.Contains(t, out, "0 lost, 0 duplicated")
}

func isNumbered(msg *rpc.Message) bool {
	_, err := strconv.ParseUint(msg.MessageId, 10, 64)
	return err == nil
}

type lossyBroker struct {
	rpc.BrokerClient
	n atomic.Int64
}

func (b *lossyBroker) Enqueue(
	ctx context.Context, in *rpc.Message, opts ...grpc.CallOption,
) (*rpc.Ack, error) {
	if isNumbered(in) && b.n.Add(1)%10 == 0 {
		return okAck, nil
	}
	return b.BrokerClient.Enqueue(ctx, in, opts...)
}

func TestRunCatchesLostMessages(t *testing.T) {
	err, out := runAgainst(quickConfig(t), &lossyBroker{BrokerClient: startHeyo(t)}, fakeProbe{})

	requireFailure(t, err, CritDelivery)
	assert.Contains(t, out, "never reached a witness")
}

type doublingBroker struct{ rpc.BrokerClient }

func (b doublingBroker) Enqueue(
	ctx context.Context, in *rpc.Message, opts ...grpc.CallOption,
) (*rpc.Ack, error) {
	if isNumbered(in) {
		b.BrokerClient.Enqueue(ctx, in, opts...)
	}
	return b.BrokerClient.Enqueue(ctx, in, opts...)
}

func TestRunCatchesDuplicatedMessages(t *testing.T) {
	err, out := runAgainst(quickConfig(t), doublingBroker{startHeyo(t)}, fakeProbe{})

	requireFailure(t, err, CritDelivery)
	assert.Contains(t, out, "twice")
}

type failingBroker struct{ rpc.BrokerClient }

func (b failingBroker) Enqueue(
	ctx context.Context, in *rpc.Message, opts ...grpc.CallOption,
) (*rpc.Ack, error) {
	if in.MessageId == "probe" {
		return b.BrokerClient.Enqueue(ctx, in, opts...)
	}
	return nil, status.Error(codes.Internal, "heyo is broken")
}

func TestRunFailsWhenEveryPublishFails(t *testing.T) {
	err, out := runAgainst(quickConfig(t), failingBroker{startHeyo(t)}, fakeProbe{})

	requireFailure(t, err, CritErrors)
	assert.Contains(t, out, "actions failed in one second")
}

type droppingBroker struct{ rpc.BrokerClient }

func (b droppingBroker) Subscription(
	ctx context.Context, in *rpc.Subscriber, opts ...grpc.CallOption,
) (grpc.ServerStreamingClient[rpc.Message], error) {
	stream, err := b.BrokerClient.Subscription(ctx, in, opts...)
	if err != nil || strings.Contains(in.ClientId, "-witness-") {
		return stream, err
	}
	return endedStream{stream}, nil
}

type endedStream struct {
	grpc.ServerStreamingClient[rpc.Message]
}

func (endedStream) Recv() (*rpc.Message, error) {
	return nil, status.Error(codes.Unavailable, "stream ended by heyo")
}

func TestRunFailsWhenHeyoDropsStreams(t *testing.T) {
	err, out := runAgainst(quickConfig(t), droppingBroker{startHeyo(t)}, fakeProbe{})

	requireFailure(t, err, CritErrors)
	assert.Contains(t, out, "subscriber streams")
}

type mutedBroker struct{ rpc.BrokerClient }

func (b mutedBroker) Subscription(
	ctx context.Context, in *rpc.Subscriber, opts ...grpc.CallOption,
) (grpc.ServerStreamingClient[rpc.Message], error) {
	if !strings.Contains(in.ClientId, "-sub-") {
		return b.BrokerClient.Subscription(ctx, in, opts...)
	}
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestRunDoesNotHangOnStuckSubscriptions(t *testing.T) {
	cfg := quickConfig(t)
	cfg.Duration = time.Minute
	cfg.CallTimeout = time.Minute // only stopping the load can free the stuck workers
	cfg.LossGrace = 2 * time.Minute
	cfg.Limits.SlowSeconds = 2
	broker := mutedBroker{startHeyo(t)}
	done := make(chan error, 1)

	go func() {
		err, _ := runAgainst(cfg, broker, fakeProbe{})
		done <- err
	}()

	select {
	case err := <-done:
		requireFailure(t, err, CritRate)
	case <-time.After(15 * time.Second):
		t.Fatal("the run hangs: stuck subscriptions block the stop")
	}
}

func TestRunStopsWhenHeyoGoesDown(t *testing.T) {
	cfg := quickConfig(t)
	cfg.Duration = time.Minute
	cfg.Limits.HealthFailures = 2
	var calls atomic.Int64
	probe := fakeProbe{healthy: func() error {
		if calls.Add(1) > 1 { // healthy for the start only
			return errors.New("connection refused")
		}
		return nil
	}}
	start := time.Now()

	err, _ := runAgainst(cfg, startHeyo(t), probe)

	requireFailure(t, err, CritDown)
	assert.Less(t, time.Since(start), 10*time.Second, "the run stops at once, not after a minute")
}

type slowBroker struct{ rpc.BrokerClient }

func (b slowBroker) Enqueue(
	ctx context.Context, in *rpc.Message, opts ...grpc.CallOption,
) (*rpc.Ack, error) {
	time.Sleep(50 * time.Millisecond)
	return b.BrokerClient.Enqueue(ctx, in, opts...)
}

func TestRunCatchesARateThatCannotBeHeld(t *testing.T) {
	cfg := quickConfig(t)
	cfg.Duration = 10 * time.Second
	cfg.Workers = 2 // 2 workers * 20 publishes/s each is far below 400 actions/s
	cfg.Limits.SlowSeconds = 2

	err, out := runAgainst(cfg, slowBroker{startHeyo(t)}, fakeProbe{})

	requireFailure(t, err, CritRate)
	assert.Contains(t, out, "slots had no free worker")
}

func TestRunCatchesGoroutinesLeftAfterTheRun(t *testing.T) {
	cfg := quickConfig(t)
	cfg.Limits.LeakWait = 300 * time.Millisecond
	var calls atomic.Int64
	probe := fakeProbe{stats: func() runtimestats.Snapshot {
		if calls.Add(1) == 1 {
			return runtimestats.Snapshot{Goroutines: 10} // before the run
		}
		return runtimestats.Snapshot{Goroutines: 500} // and it never goes down
	}}

	err, out := runAgainst(cfg, startHeyo(t), probe)

	requireFailure(t, err, CritGrowth)
	assert.Contains(t, out, "kept 500 goroutines after the run, 10 before")
}

func TestRunRefusesABadConfig(t *testing.T) {
	cfg := quickConfig(t)
	cfg.Rate = 0

	err, _ := runAgainst(cfg, startHeyo(t), fakeProbe{})

	var failure *Failure
	assert.Error(t, err)
	assert.False(t, errors.As(err, &failure), "a bad config is not a heyo failure")
}
