package loadtest

import "time"

type Pacer struct {
	rate   float64
	start  time.Time
	issued uint64
	now    func() time.Time
}

func NewPacer(rate float64, now func() time.Time) *Pacer {
	return &Pacer{rate: rate, start: now(), now: now}
}

func (p *Pacer) Due() uint64 {
	// The small margin keeps float error (1004.9999 for 1005) from delaying a slot.
	want := uint64(p.now().Sub(p.start).Seconds()*p.rate + 1e-6)
	if want <= p.issued {
		return 0
	}
	due := want - p.issued
	p.issued = want
	return due
}
