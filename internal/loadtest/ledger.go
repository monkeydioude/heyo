package loadtest

import (
	"errors"
	"sync/atomic"
)

var ErrLedgerFull = errors.New("ledger full: the run published more than planned")

type Ledger struct {
	topics uint64
	next   atomic.Uint64
	acked  *Bitset
}

func NewLedger(topics int, capacity uint64) *Ledger {
	return &Ledger{topics: uint64(topics), acked: NewBitset(capacity)}
}

func (l *Ledger) Next() (uint64, error) {
	seq := l.next.Add(1) - 1
	if seq >= l.acked.Size() {
		return 0, ErrLedgerFull
	}
	return seq, nil
}

func (l *Ledger) Topic(seq uint64) uint64 {
	return seq % l.topics
}

func (l *Ledger) Ack(seq uint64) {
	l.acked.Set(seq)
}

func (l *Ledger) Issued() uint64 {
	return min(l.next.Load(), l.acked.Size())
}

func (l *Ledger) NewRecord(topic int) *Record {
	return &Record{topic: uint64(topic), seen: NewBitset(l.acked.Size())}
}

func (l *Ledger) Missing(r *Record, from, to uint64) uint64 {
	var missing uint64
	for seq := l.firstOfTopic(r.topic, from); seq < to; seq += l.topics {
		if l.acked.Has(seq) && !r.seen.Has(seq) {
			missing++
		}
	}
	return missing
}

func (l *Ledger) firstOfTopic(topic, from uint64) uint64 {
	return from + (topic+l.topics-from%l.topics)%l.topics
}

type Record struct {
	topic      uint64
	seen       *Bitset
	duplicates atomic.Uint64
}

func (r *Record) Receive(seq uint64) (duplicate bool) {
	if r.seen.Set(seq) {
		r.duplicates.Add(1)
		return true
	}
	return false
}

func (r *Record) Duplicates() uint64 {
	return r.duplicates.Load()
}
