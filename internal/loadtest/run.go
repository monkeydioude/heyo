package loadtest

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/monkeydioude/heyo/pkg/rpc"
)

const (
	dispatchTick = 5 * time.Millisecond
	pollEvery    = 100 * time.Millisecond
	readyTimeout = 10 * time.Second
)

var ErrWitnessesNotReady = errors.New("witnesses could not subscribe in time")

type Deps struct {
	Brokers []rpc.BrokerClient // one per gRPC connection to heyo
	Probe   Probe
	Out     io.Writer
}

type run struct {
	cfg       Config
	deps      Deps
	topics    Topics
	ledger    *Ledger
	pool      *Pool
	counters  *Counters
	witnesses []*Witness
	dropped   chan error // witness streams heyo ended
	loss      *LossWatch
	judge     *Judge
	report    Reporter
	cpu       cpuMeter
	summary   Summary
}

func Run(ctx context.Context, cfg Config, deps Deps) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	if len(deps.Brokers) == 0 {
		return errors.New("no broker connection")
	}
	return newRun(cfg, deps).execute(ctx)
}

func newRun(cfg Config, deps Deps) *run {
	return &run{
		cfg:      cfg,
		deps:     deps,
		topics:   NewTopics(cfg.RunID, cfg.Topics),
		ledger:   NewLedger(cfg.Topics, cfg.ledgerCapacity()),
		pool:     &Pool{},
		counters: &Counters{},
		dropped:  make(chan error, cfg.Topics*cfg.Witnesses),
		judge:    NewJudge(cfg.Limits, cfg.Rate),
		report:   Reporter{out: deps.Out},
	}
}

func (r *run) execute(ctx context.Context) error {
	if err := r.waitHealthy(ctx); err != nil {
		return err
	}
	r.baseline(ctx)
	witnessCtx, stopWitnesses := context.WithCancel(ctx)
	defer stopWitnesses()
	if err := r.startWitnesses(witnessCtx); err != nil {
		return err
	}
	loadCtx, stopLoad := context.WithCancel(ctx)
	defer stopLoad()
	actor := r.newActor(loadCtx)
	r.prefill(actor)

	started := time.Now()
	err := r.load(ctx, actor, stopLoad)
	r.summary.Elapsed = time.Since(started)
	if err == nil {
		err = r.drain(ctx)
	}
	r.stopClients(stopWitnesses, stopLoad)
	if err == nil {
		err = r.checkLeak(ctx)
	}
	r.summary.Err = err
	r.report.Summary(r.summary)
	return err
}

func (r *run) waitHealthy(ctx context.Context) error {
	deadline := time.Now().Add(readyTimeout)
	for {
		err := r.deps.Probe.Healthy(ctx)
		if err == nil {
			return nil
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			return fmt.Errorf("heyo is not healthy: %w", err)
		}
		time.Sleep(pollEvery)
	}
}

func (r *run) baseline(ctx context.Context) {
	snap, err := r.deps.Probe.Stats(ctx)
	if err != nil {
		r.report.Note("no heyo stats, the growth criterion is skipped: %v", err)
		return
	}
	r.summary.HasStats = true
	r.summary.Before = snap
	r.summary.Peak = snap
}

func (r *run) newActor(ctx context.Context) *Actor {
	return &Actor{
		ctx:      ctx,
		runID:    r.cfg.RunID,
		brokers:  r.deps.Brokers,
		topics:   r.topics,
		ledger:   r.ledger,
		pool:     r.pool,
		counters: r.counters,
		payload:  strings.Repeat("x", r.cfg.PayloadSize),
		timeout:  r.cfg.CallTimeout,
	}
}

func (r *run) prefill(actor *Actor) {
	for i := range r.cfg.Subscribers {
		clientID := fmt.Sprintf("%s-pre-%d", r.cfg.RunID, i)
		if err := actor.subscribe(uint64(i), uint64(i), clientID); err != nil {
			r.counters.Failed(Subscribe)
		}
	}
}

func (r *run) stopClients(stopWitnesses, stopLoad context.CancelFunc) {
	for _, w := range r.witnesses {
		w.Stop()
	}
	stopWitnesses()
	r.pool.CloseAll()
	stopLoad()
}
