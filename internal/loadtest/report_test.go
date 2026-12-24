package loadtest

import (
	"bytes"
	"testing"
	"time"

	"github.com/monkeydioude/heyo/internal/service/runtimestats"
	"github.com/stretchr/testify/assert"
)

func TestCPUMeterGivesTheShareOfACoreSinceLastCall(t *testing.T) {
	var m cpuMeter
	start := time.Unix(100, 0)

	assert.Zero(t, m.Percent(10, start), "first call has nothing to compare with")
	assert.InDelta(t, 150, m.Percent(13, start.Add(2*time.Second)), 0.001)
}

func TestPeakKeepsTheHighest(t *testing.T) {
	before := runtimestats.Snapshot{Goroutines: 5, HeapBytes: 100}
	now := runtimestats.Snapshot{Goroutines: 3, HeapBytes: 200}
	p := peak(before, now)

	assert.Equal(t, 5, p.Goroutines)
	assert.Equal(t, uint64(200), p.HeapBytes)
}

func TestSummaryEndsWithTheVerdict(t *testing.T) {
	var out bytes.Buffer
	r := Reporter{out: &out}

	r.Summary(Summary{Elapsed: time.Second})
	assert.Contains(t, out.String(), "PASS")

	out.Reset()
	r.Summary(Summary{Err: &Failure{CritDown, "gone"}})
	assert.Contains(t, out.String(), "FAIL [heyo down]: gone")
}
