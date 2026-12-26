package loadtest

import (
	"strconv"
	"sync"
	"sync/atomic"
)

type Witness struct {
	record    *Record
	ready     chan struct{}
	readyOnce sync.Once
	stopping  atomic.Bool
}

func NewWitness(record *Record) *Witness {
	return &Witness{record: record, ready: make(chan struct{})}
}

func (w *Witness) Watch(stream Receiver) error {
	for {
		msg, err := stream.Recv()
		if err != nil {
			if w.stopping.Load() {
				return nil
			}
			return err
		}
		w.receive(msg.GetMessageId())
	}
}

func (w *Witness) receive(messageID string) {
	w.readyOnce.Do(func() { close(w.ready) })
	if seq, err := strconv.ParseUint(messageID, 10, 64); err == nil {
		w.record.Receive(seq)
	}
}

func (w *Witness) IsReady() bool {
	select {
	case <-w.ready:
		return true
	default:
		return false
	}
}

func (w *Witness) Stop() {
	w.stopping.Store(true)
}
