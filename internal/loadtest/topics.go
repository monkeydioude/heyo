package loadtest

import "fmt"

type Topics struct {
	busy  []string
	empty string
}

func NewTopics(runID string, n int) Topics {
	busy := make([]string, n)
	for i := range busy {
		busy[i] = fmt.Sprintf("%s-topic-%d", runID, i)
	}
	return Topics{busy: busy, empty: runID + "-empty"}
}

func (t Topics) Busy(i uint64) string {
	return t.busy[i%uint64(len(t.busy))]
}

func (t Topics) Count() int {
	return len(t.busy)
}

func (t Topics) Empty() string {
	return t.empty
}
