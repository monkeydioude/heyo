package loadtest

import (
	"errors"
	"testing"

	"github.com/monkeydioude/heyo/internal/service/runtimestats"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func fullRate() Sample {
	return Sample{
		Counts: Second{
			Done: [kindCount]int64{
				25, 25, 25, 25,
			},
		},
	}
}

func requireFailure(t *testing.T, err error, criterion string) {
	t.Helper()
	var f *Failure
	require.ErrorAs(t, err, &f)
	assert.Equal(t, criterion, f.Criterion)
}

func TestHealthyFullRateSamplePasses(t *testing.T) {
	j := NewJudge(DefaultLimits(), 100)

	assert.NoError(t, j.Check(fullRate()))
}

func TestHeyoIsDownAfterFailedHealthchecksInARow(t *testing.T) {
	limits := DefaultLimits()
	limits.HealthFailures = 2
	j := NewJudge(limits, 100)
	down := fullRate()
	down.HealthErr = errors.New("connection refused")

	assert.NoError(t, j.Check(down))
	assert.NoError(t, j.Check(fullRate()), "a success resets the count")
	assert.NoError(t, j.Check(down))
	requireFailure(t, j.Check(down), CritDown)
}

func TestRateNotHeldAfterSlowSecondsInARow(t *testing.T) {
	limits := DefaultLimits()
	limits.SlowSeconds = 2
	j := NewJudge(limits, 100)
	slow := Sample{Counts: Second{Done: [kindCount]int64{20, 20, 20, 20}}} // 80 < 90

	assert.NoError(t, j.Check(slow))
	requireFailure(t, j.Check(slow), CritRate)
}

func TestLostOrDuplicatedMessagesFail(t *testing.T) {
	lost := fullRate()
	lost.Lost = 1
	duplicated := fullRate()
	duplicated.Duplicates = 1

	requireFailure(t, NewJudge(DefaultLimits(), 100).Check(lost), CritDelivery)
	requireFailure(t, NewJudge(DefaultLimits(), 100).Check(duplicated), CritDelivery)
}

func TestCeilingsFail(t *testing.T) {
	limits := DefaultLimits()
	limits.MaxGoroutines = 10
	limits.MaxHeapBytes = 1000
	tooManyGoroutines := fullRate()
	tooManyGoroutines.HasStats = true
	tooManyGoroutines.Stats = runtimestats.Snapshot{Goroutines: 11}
	tooMuchHeap := fullRate()
	tooMuchHeap.HasStats = true
	tooMuchHeap.Stats = runtimestats.Snapshot{HeapBytes: 1001}

	requireFailure(t, NewJudge(limits, 100).Check(tooManyGoroutines), CritGrowth)
	requireFailure(t, NewJudge(limits, 100).Check(tooMuchHeap), CritGrowth)
}

func TestLeak(t *testing.T) {
	before := runtimestats.Snapshot{Goroutines: 10}

	assert.Nil(t, leak(before, runtimestats.Snapshot{Goroutines: 15}, 5))
	f := leak(before, runtimestats.Snapshot{Goroutines: 16}, 5)
	require.NotNil(t, f)
	assert.Equal(t, CritGrowth, f.Criterion)
}
