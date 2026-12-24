package loadtest

import (
	"fmt"
	"io"
	"time"

	"github.com/monkeydioude/heyo/internal/service/runtimestats"
)

type Reporter struct {
	out io.Writer
}

func (r Reporter) Header() {
	fmt.Fprintf(r.out, "%6s %7s %6s %6s %6s %6s %6s %6s %7s %6s %5s %4s | %10s %9s %5s\n",
		"time", "actions", "sub", "unsub", "pub", "empty", "errors", "missed", "dropped",
		"subs", "lost", "dup", "goroutines", "heap", "cpu")
}

func (r Reporter) Line(sec int, s Sample, subs int) {
	c := s.Counts
	fmt.Fprintf(r.out, "%5ds %7d %6d %6d %6d %6d %6d %6d %7d %6d %5d %4d | %s\n",
		sec, c.Actions(), c.Done[Subscribe], c.Done[Unsubscribe], c.Done[Publish], c.Done[PublishEmpty],
		c.Errors(), c.Missed, c.Dropped, subs, s.Lost, s.Duplicates, heyoColumns(s))
}

func heyoColumns(s Sample) string {
	if s.HealthErr != nil {
		return "heyo not answering"
	}
	if !s.HasStats {
		return fmt.Sprintf("%10s %9s %5s", "n/a", "n/a", "n/a")
	}
	return fmt.Sprintf("%10d %9s %4.0f%%",
		s.Stats.Goroutines, megabytes(s.Stats.HeapBytes), s.CPUPercent)
}

func (r Reporter) Note(format string, args ...any) {
	fmt.Fprintf(r.out, "-- "+format+"\n", args...)
}

type Summary struct {
	Totals     Second
	Elapsed    time.Duration
	Published  uint64 // numbered messages heyo acked or not
	Lost       uint64
	Duplicates uint64
	Peak       runtimestats.Snapshot
	Before     runtimestats.Snapshot
	After      runtimestats.Snapshot
	HasStats   bool
	Err        error
}

func (r Reporter) Summary(s Summary) {
	t := s.Totals
	perSecond := float64(t.Actions()) / max(s.Elapsed.Seconds(), 1)
	fmt.Fprintf(r.out, "\nactions %d in %s (%.0f/s): ",
		t.Actions(), s.Elapsed.Round(time.Second), perSecond)
	fmt.Fprintf(r.out, "subscribe %d, unsubscribe %d, publish %d, publish-empty %d\n",
		t.Done[Subscribe], t.Done[Unsubscribe], t.Done[Publish], t.Done[PublishEmpty])
	fmt.Fprintf(r.out, "errors %d, missed slots %d, dropped streams %d\n",
		t.Errors(), t.Missed, t.Dropped)
	fmt.Fprintf(r.out, "witnesses: %d numbered messages, %d lost, %d duplicated\n",
		s.Published, s.Lost, s.Duplicates)
	if s.HasStats {
		fmt.Fprintf(r.out, "heyo goroutines: %d before, peak %d, %d after; heap peak %s\n",
			s.Before.Goroutines, s.Peak.Goroutines, s.After.Goroutines, megabytes(s.Peak.HeapBytes))
	}
	r.verdict(s.Err)
}

func (r Reporter) verdict(err error) {
	if err != nil {
		fmt.Fprintln(r.out, err)
		return
	}
	fmt.Fprintln(r.out, "PASS")
}

type cpuMeter struct {
	lastCPU float64
	lastAt  time.Time
}

func (m *cpuMeter) Percent(cpuSeconds float64, at time.Time) float64 {
	defer func() { m.lastCPU, m.lastAt = cpuSeconds, at }()
	if m.lastAt.IsZero() {
		return 0
	}
	elapsed := at.Sub(m.lastAt).Seconds()
	if elapsed <= 0 {
		return 0
	}
	return (cpuSeconds - m.lastCPU) / elapsed * 100
}

func peak(p, s runtimestats.Snapshot) runtimestats.Snapshot {
	p.Goroutines = max(p.Goroutines, s.Goroutines)
	p.HeapBytes = max(p.HeapBytes, s.HeapBytes)
	return p
}
