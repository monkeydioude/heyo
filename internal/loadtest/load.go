package loadtest

import (
	"context"
	"fmt"
	"sync"
	"time"
)

func (r *run) load(ctx context.Context, actor *Actor, stopLoad context.CancelFunc) error {
	jobs, workers := r.startWorkers(actor)
	stopDispatch := r.startDispatch(jobs)

	r.report.Header()
	err := r.monitor(ctx)

	stopDispatch()
	if err != nil {
		stopLoad()
	}
	close(jobs)
	workers.Wait()
	return err
}

func (r *run) startWorkers(actor *Actor) (chan uint64, *sync.WaitGroup) {
	jobs := make(chan uint64, r.cfg.Workers)
	workers := &sync.WaitGroup{}
	for range r.cfg.Workers {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for slot := range jobs {
				actor.Do(slot)
			}
		}()
	}
	return jobs, workers
}

func (r *run) startDispatch(jobs chan<- uint64) (stop func()) {
	stopped := make(chan struct{})
	dispatched := make(chan struct{})
	go func() {
		defer close(dispatched)
		r.dispatch(jobs, stopped)
	}()
	return func() {
		close(stopped)
		<-dispatched
	}
}

func (r *run) dispatch(jobs chan<- uint64, stop <-chan struct{}) {
	pacer := NewPacer(r.cfg.Rate, time.Now)
	ticker := time.NewTicker(dispatchTick)
	defer ticker.Stop()
	var slot uint64
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			for due := pacer.Due(); due > 0; due-- {
				select {
				case jobs <- slot:
				default:
					r.counters.Missed()
				}
				slot++
			}
		}
	}
}

func (r *run) monitor(ctx context.Context) error {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	deadline := time.After(r.cfg.Duration)
	for sec := 1; ; sec++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-r.dropped:
			return r.witnessDropped(ctx, err)
		case <-deadline:
			return nil
		case <-ticker.C:
			if err := r.second(ctx, sec); err != nil {
				return err
			}
		}
	}
}

func (r *run) witnessDropped(ctx context.Context, streamErr error) error {
	if err := r.deps.Probe.Healthy(ctx); err != nil {
		detail := fmt.Sprintf("heyo stopped answering: %v (witness stream: %v)", err, streamErr)
		return &Failure{CritDown, detail}
	}
	return &Failure{CritDelivery, "heyo dropped a witness: " + streamErr.Error()}
}

func (r *run) second(ctx context.Context, sec int) error {
	s := r.sample(ctx)
	r.report.Line(sec, s, r.pool.Len())
	return r.judge.Check(s)
}

func (r *run) sample(ctx context.Context) Sample {
	s := Sample{
		Counts:     r.counters.Take(),
		Lost:       r.loss.Tick(),
		Duplicates: r.loss.Duplicates(),
		HealthErr:  r.deps.Probe.Healthy(ctx),
	}
	r.summary.Totals.Add(s.Counts)
	if r.summary.HasStats {
		r.addStats(ctx, &s)
	}
	return s
}

func (r *run) addStats(ctx context.Context, s *Sample) {
	snap, err := r.deps.Probe.Stats(ctx)
	if err != nil {
		return
	}
	s.Stats, s.HasStats = snap, true
	s.CPUPercent = r.cpu.Percent(snap.CPUSeconds, time.Now())
	r.summary.Peak = peak(r.summary.Peak, snap)
}

func (r *run) drain(ctx context.Context) error {
	r.summary.Totals.Add(r.counters.Take())
	deadline := time.Now().Add(r.cfg.LossGrace)
	lost := r.loss.Final()
	for lost > 0 && time.Now().Before(deadline) && ctx.Err() == nil {
		time.Sleep(pollEvery)
		lost = r.loss.Final()
	}
	r.summary.Published = r.ledger.Issued()
	r.summary.Lost = lost
	r.summary.Duplicates = r.loss.Duplicates()
	return firstFailure(delivery(lost, r.summary.Duplicates))
}

func (r *run) checkLeak(ctx context.Context) error {
	if !r.summary.HasStats {
		return nil
	}
	deadline := time.Now().Add(r.cfg.Limits.LeakWait)
	for {
		after, err := r.deps.Probe.Stats(ctx)
		if err == nil {
			r.summary.After = after
		}
		failure := leak(r.summary.Before, r.summary.After, r.cfg.Limits.LeakMargin)
		if err == nil && failure == nil {
			return nil
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			return firstFailure(failure, statsGone(err))
		}
		time.Sleep(pollEvery)
	}
}

func statsGone(err error) *Failure {
	if err == nil {
		return nil
	}
	return &Failure{CritDown, "heyo stopped answering after the run: " + err.Error()}
}
