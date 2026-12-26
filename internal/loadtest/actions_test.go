package loadtest

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/monkeydioude/heyo/pkg/rpc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var okAck = &rpc.Ack{Code: rpc.AckCode_OK}

func newTestActor(t *testing.T, broker *fakeBroker) *Actor {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	return &Actor{
		ctx:      ctx,
		runID:    "test",
		brokers:  []rpc.BrokerClient{broker},
		topics:   NewTopics("test", 2),
		ledger:   NewLedger(2, 64),
		pool:     &Pool{},
		counters: &Counters{},
		payload:  "xx",
		timeout:  time.Second,
	}
}

func slotOf(k Kind) uint64 { return uint64(k) }

func doTimes(a *Actor, k Kind, times int) {
	for range times {
		a.Do(slotOf(k))
	}
}

func TestPublishSendsANumberedMessageAndRecordsTheAck(t *testing.T) {
	broker := &fakeBroker{ack: okAck}
	a := newTestActor(t, broker)

	a.Do(slotOf(Publish))
	a.Do(slotOf(Publish) + 4)

	require.Len(t, broker.enqueued, 2)
	assert.Equal(t, "0", broker.enqueued[0].MessageId)
	assert.Equal(t, "test-topic-0", broker.enqueued[0].Event)
	assert.Equal(t, "test-topic-1", broker.enqueued[1].Event)
	assert.Equal(t, "xx", broker.enqueued[0].Data)
	assert.True(t, a.ledger.acked.Has(0))
	assert.Equal(t, Second{Done: [kindCount]int64{Publish: 2}}, a.counters.Take())
}

func TestPublishNotAckedIsAnError(t *testing.T) {
	a := newTestActor(t, &fakeBroker{ack: &rpc.Ack{Code: rpc.AckCode_INTERNAL_ERROR}})

	a.Do(slotOf(Publish))

	assert.False(t, a.ledger.acked.Has(0))
	assert.Equal(t, int64(1), a.counters.Take().Failed[Publish])
}

func TestPublishEmptyAcceptsTheUnknownEventAnswer(t *testing.T) {
	unknown := status.Error(codes.Unknown, "test-empty: try to reach an unknown event")
	broker := &fakeBroker{err: unknown}
	a := newTestActor(t, broker)

	a.Do(slotOf(PublishEmpty))

	require.Len(t, broker.enqueued, 1)
	assert.Equal(t, "test-empty", broker.enqueued[0].Event)
	assert.Zero(t, a.counters.Take().Errors())
}

func TestPublishEmptyCountsOtherErrors(t *testing.T) {
	a := newTestActor(t, &fakeBroker{err: status.Error(codes.Unavailable, "connection refused")})

	a.Do(slotOf(PublishEmpty))

	assert.Equal(t, int64(1), a.counters.Take().Failed[PublishEmpty])
}

func TestSubscribeThenUnsubscribe(t *testing.T) {
	broker := &fakeBroker{}
	a := newTestActor(t, broker)

	a.Do(slotOf(Subscribe))
	require.Equal(t, 1, a.pool.Len())
	stream := broker.lastStream()
	a.Do(slotOf(Unsubscribe))

	assert.Zero(t, a.pool.Len())
	assert.Eventually(t, func() bool { return stream.ctx.Err() != nil }, time.Second, time.Millisecond)
	assert.Zero(t, a.counters.Take().Dropped, "an unsubscribe is not a drop")
}

func TestUnsubscribeWithNobodyLeftIsNotAnError(t *testing.T) {
	a := newTestActor(t, &fakeBroker{})

	a.Do(slotOf(Unsubscribe))

	assert.Equal(t, Second{Done: [kindCount]int64{Unsubscribe: 1}}, a.counters.Take())
}

func TestUnsubscribeWithNobodyLeftClosesTheNextSubscription(t *testing.T) {
	broker := &fakeBroker{}
	a := newTestActor(t, broker)

	a.Do(slotOf(Unsubscribe))
	a.Do(slotOf(Subscribe))

	assert.Zero(t, a.pool.Len())
	assert.Error(t, broker.lastStream().ctx.Err())
	assert.Zero(t, a.counters.Take().Dropped, "a late unsubscribe is not a drop")
}

func TestSubscribersStaySteadyWhenUnsubscribesRunAhead(t *testing.T) {
	a := newTestActor(t, &fakeBroker{})
	doTimes(a, Subscribe, 2)

	for range 5 {
		doTimes(a, Unsubscribe, 3)
		doTimes(a, Subscribe, 3)
	}

	assert.Equal(t, 2, a.pool.Len())
}

func TestFailedSubscribesDoNotUseUpTheSubscribers(t *testing.T) {
	broker := &fakeBroker{}
	a := newTestActor(t, broker)
	doTimes(a, Subscribe, 2)

	broker.subErr = errors.New("refused")
	doTimes(a, Subscribe, 5)
	doTimes(a, Unsubscribe, 5)

	assert.Equal(t, 2, a.pool.Len())
}

func TestFailedSubscribeCancelsALateUnsubscribe(t *testing.T) {
	broker := &fakeBroker{subErr: errors.New("refused")}
	a := newTestActor(t, broker)
	a.Do(slotOf(Unsubscribe))
	a.Do(slotOf(Subscribe))

	broker.subErr = nil
	a.Do(slotOf(Subscribe))

	assert.Equal(t, 1, a.pool.Len())
}

func TestSubscriptionEndedByHeyoIsCountedAsDropped(t *testing.T) {
	broker := &fakeBroker{}
	a := newTestActor(t, broker)
	a.Do(slotOf(Subscribe))
	a.counters.Take()

	broker.lastStream().fail <- errors.New("connection reset")

	droppedOne := func() bool { return a.counters.Take().Dropped == 1 }
	assert.Eventually(t, droppedOne, time.Second, time.Millisecond)
}

func TestSubscribeErrorIsCounted(t *testing.T) {
	a := newTestActor(t, &fakeBroker{subErr: errors.New("refused")})

	a.Do(slotOf(Subscribe))

	assert.Equal(t, int64(1), a.counters.Take().Failed[Subscribe])
	assert.Zero(t, a.pool.Len())
}

func TestSubscribeThatHeyoNeverOpensIsAnError(t *testing.T) {
	a := newTestActor(t, &fakeBroker{hang: true})
	a.timeout = 50 * time.Millisecond

	a.Do(slotOf(Subscribe))

	assert.Equal(t, int64(1), a.counters.Take().Failed[Subscribe])
	assert.Zero(t, a.pool.Len())
}

func TestStoppedActorSkipsActions(t *testing.T) {
	broker := &fakeBroker{ack: okAck}
	a := newTestActor(t, broker)
	stopped, stop := context.WithCancel(context.Background())
	stop()
	a.ctx = stopped

	for kind := range kindCount {
		a.Do(slotOf(kind))
	}

	assert.Empty(t, broker.enqueued)
	assert.Equal(t, Second{}, a.counters.Take(), "skipped actions are not counted")
}

func newFakeBrokers(n int) []*fakeBroker {
	brokers := make([]*fakeBroker, n)
	for i := range brokers {
		brokers[i] = &fakeBroker{ack: okAck}
	}
	return brokers
}

func TestEveryKindGoesThroughEveryConnection(t *testing.T) {
	for _, conns := range []int{1, 2, 3, 4, 8} {
		t.Run(fmt.Sprintf("%d connections", conns), func(t *testing.T) {
			brokers := newFakeBrokers(conns)
			a := newTestActor(t, brokers[0])
			a.brokers = nil
			for _, b := range brokers {
				a.brokers = append(a.brokers, b)
			}

			for slot := range uint64(conns) * uint64(kindCount) {
				a.Do(slot)
			}

			for i, b := range brokers {
				assert.Len(t, b.streams, 1, "connection %d: one subscribe", i)
				assert.Len(t, b.enqueued, 2, "connection %d: one publish, one publish-empty", i)
			}
		})
	}
}
