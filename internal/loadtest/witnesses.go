package loadtest

import (
	"context"
	"fmt"
	"time"

	"github.com/monkeydioude/heyo/pkg/rpc"
)

func (r *run) startWitnesses(ctx context.Context) error {
	var records []*Record
	for topic := range r.cfg.Topics {
		for i := range r.cfg.Witnesses {
			record := r.ledger.NewRecord(topic)
			if err := r.startWitness(ctx, topic, i, record); err != nil {
				return err
			}
			records = append(records, record)
		}
	}
	r.loss = NewLossWatch(r.ledger, records, r.cfg.lossGraceSeconds())
	return r.waitWitnessesReady(ctx)
}

func (r *run) startWitness(ctx context.Context, topic, i int, record *Record) error {
	subscriber := &rpc.Subscriber{
		Event:    r.topics.Busy(uint64(topic)),
		ClientId: fmt.Sprintf("%s-witness-%d-%d", r.cfg.RunID, topic, i),
		Name:     "loadtest-witness",
	}
	broker := r.witnessBroker(topic, i)
	stream, cancel, err := openStream(ctx, broker, subscriber, r.cfg.CallTimeout)
	if err != nil {
		return fmt.Errorf("witness could not subscribe: %w", err)
	}
	w := NewWitness(record)
	r.witnesses = append(r.witnesses, w)
	go func() {
		defer cancel()
		if err := w.Watch(stream); err != nil {
			r.dropped <- err
		}
	}()
	return nil
}

func (r *run) witnessBroker(topic, i int) rpc.BrokerClient {
	n := topic*r.cfg.Witnesses + i
	return r.deps.Brokers[n%len(r.deps.Brokers)]
}

func (r *run) waitWitnessesReady(ctx context.Context) error {
	deadline := time.Now().Add(readyTimeout)
	for !r.witnessesReady() {
		if time.Now().After(deadline) || ctx.Err() != nil {
			return ErrWitnessesNotReady
		}
		r.sendProbes(ctx)
		time.Sleep(pollEvery)
	}
	return nil
}

func (r *run) witnessesReady() bool {
	for _, w := range r.witnesses {
		if !w.IsReady() {
			return false
		}
	}
	return true
}

func (r *run) sendProbes(ctx context.Context) {
	for topic := range r.cfg.Topics {
		callCtx, cancel := context.WithTimeout(ctx, r.cfg.CallTimeout)
		_, _ = r.deps.Brokers[0].Enqueue(callCtx, &rpc.Message{
			Event:      r.topics.Busy(uint64(topic)),
			MessageId:  "probe",
			ClientName: "loadtest",
		})
		cancel()
	}
}
