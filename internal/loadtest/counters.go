package loadtest

import "sync/atomic"

// Kind is one of the four actions.
type Kind int

const (
	Subscribe Kind = iota
	Unsubscribe
	Publish
	PublishEmpty
	kindCount
)

func KindOf(slot uint64) Kind {
	return Kind(slot % uint64(kindCount))
}

func (k Kind) String() string {
	return [...]string{"subscribe", "unsubscribe", "publish", "publish-empty"}[k]
}

type Counters struct {
	done    [kindCount]atomic.Int64
	failed  [kindCount]atomic.Int64
	missed  atomic.Int64
	dropped atomic.Int64
}

func (c *Counters) Done(k Kind) { c.done[k].Add(1) }

func (c *Counters) Failed(k Kind) { c.failed[k].Add(1) }

func (c *Counters) Missed() { c.missed.Add(1) }

func (c *Counters) Dropped() { c.dropped.Add(1) }

func (c *Counters) Take() Second {
	var s Second
	for k := range kindCount {
		s.Done[k] = c.done[k].Swap(0)
		s.Failed[k] = c.failed[k].Swap(0)
	}
	s.Missed = c.missed.Swap(0)
	s.Dropped = c.dropped.Swap(0)
	return s
}

type Second struct {
	Done    [kindCount]int64
	Failed  [kindCount]int64
	Missed  int64
	Dropped int64
}

func (s Second) Actions() int64 {
	return sum(s.Done)
}

func (s Second) Errors() int64 {
	return sum(s.Failed)
}

func (s Second) Succeeded() int64 {
	return s.Actions() - s.Errors()
}

func (s Second) ErrorRatio() float64 {
	if s.Actions() == 0 {
		return 0
	}
	return float64(s.Errors()) / float64(s.Actions())
}

func (s *Second) Add(o Second) {
	for k := range kindCount {
		s.Done[k] += o.Done[k]
		s.Failed[k] += o.Failed[k]
	}
	s.Missed += o.Missed
	s.Dropped += o.Dropped
}

func sum(counts [kindCount]int64) int64 {
	var n int64
	for _, c := range counts {
		n += c
	}
	return n
}
