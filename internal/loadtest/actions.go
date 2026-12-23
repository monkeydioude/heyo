package loadtest

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/monkeydioude/heyo/pkg/rpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var ErrUnexpectedAck = errors.New("heyo did not ack with OK")

type Receiver interface {
	Recv() (*rpc.Message, error)
}

type Actor struct {
	ctx      context.Context
	runID    string
	brokers  []rpc.BrokerClient
	topics   Topics
	ledger   *Ledger
	pool     *Pool
	counters *Counters
	payload  string
	timeout  time.Duration
}

func (a *Actor) Do(slot uint64) {
	if a.stopped() {
		return
	}
	kind := KindOf(slot)
	err := a.perform(kind, slot)
	a.counters.Done(kind)
	if err != nil {
		a.counters.Failed(kind)
	}
}

func (a *Actor) perform(kind Kind, slot uint64) error {
	switch kind {
	case Subscribe:
		clientID := fmt.Sprintf("%s-sub-%d", a.runID, slot)
		return a.subscribe(slot, slot/uint64(kindCount), clientID)
	case Unsubscribe:
		a.unsubscribe()
		return nil
	case Publish:
		return a.publish(slot)
	default:
		return a.publishEmpty(slot)
	}
}

func (a *Actor) stopped() bool {
	return a.ctx.Err() != nil
}

func (a *Actor) subscribe(slot, topic uint64, clientID string) error {
	subscriber := &rpc.Subscriber{
		Event:    a.topics.Busy(topic),
		ClientId: clientID,
		Name:     "loadtest",
	}
	stream, cancel, err := openStream(a.ctx, a.broker(slot), subscriber, a.timeout)
	if err != nil {
		return err
	}
	sub := &churnSub{cancel: cancel}
	a.pool.Push(sub)
	go a.drain(stream, sub)
	return nil
}

func (a *Actor) drain(stream Receiver, sub *churnSub) {
	defer sub.cancel()
	for {
		if _, err := stream.Recv(); err != nil {
			if !sub.closing.Load() && a.ctx.Err() == nil {
				a.counters.Dropped()
			}
			return
		}
	}
}

func (a *Actor) unsubscribe() {
	if sub, ok := a.pool.Pop(); ok {
		sub.close()
	}
}

func (a *Actor) publish(slot uint64) error {
	seq, err := a.ledger.Next()
	if err != nil {
		return err
	}
	ack, err := a.enqueue(slot, a.topics.Busy(a.ledger.Topic(seq)), strconv.FormatUint(seq, 10))
	if err != nil {
		return err
	}
	if ack.GetCode() != rpc.AckCode_OK {
		return fmt.Errorf("%w: %s", ErrUnexpectedAck, ack.GetCode())
	}
	a.ledger.Ack(seq)
	return nil
}

func (a *Actor) publishEmpty(slot uint64) error {
	_, err := a.enqueue(slot, a.topics.Empty(), "empty")
	if err == nil || isUnknownEvent(err) {
		return nil
	}
	return err
}

func (a *Actor) enqueue(slot uint64, topic, messageID string) (*rpc.Ack, error) {
	ctx, cancel := context.WithTimeout(a.ctx, a.timeout)
	defer cancel()
	return a.broker(slot).Enqueue(ctx, &rpc.Message{
		Event:      topic,
		Data:       a.payload,
		MessageId:  messageID,
		ClientId:   a.runID,
		ClientName: "loadtest",
	})
}

func (a *Actor) broker(slot uint64) rpc.BrokerClient {
	return a.brokers[slot%uint64(len(a.brokers))]
}

func isUnknownEvent(err error) bool {
	st := status.Convert(err)
	return st.Code() == codes.Unknown && strings.Contains(st.Message(), "unknown event")
}
