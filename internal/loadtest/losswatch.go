package loadtest

type LossWatch struct {
	ledger  *Ledger
	records []*Record
	grace   int      // seconds to wait before checking a message
	marks   []uint64 // Issued at each of the last grace+1 ticks
	checked uint64   // messages before this number are checked
}

func NewLossWatch(ledger *Ledger, records []*Record, grace int) *LossWatch {
	return &LossWatch{ledger: ledger, records: records, grace: grace}
}

func (w *LossWatch) Tick() uint64 {
	w.marks = append(w.marks, w.ledger.Issued())
	if len(w.marks) <= w.grace {
		return 0
	}
	w.marks = w.marks[len(w.marks)-w.grace-1:]
	upTo := w.marks[0]
	lost := w.missing(w.checked, upTo)
	w.checked = upTo
	return lost
}

func (w *LossWatch) Final() uint64 {
	return w.missing(0, w.ledger.Issued())
}

func (w *LossWatch) Duplicates() uint64 {
	var n uint64
	for _, r := range w.records {
		n += r.Duplicates()
	}
	return n
}

func (w *LossWatch) missing(from, to uint64) uint64 {
	var n uint64
	for _, r := range w.records {
		n += w.ledger.Missing(r, from, to)
	}
	return n
}
