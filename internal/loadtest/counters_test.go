package loadtest

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestKindsTakeTurns(t *testing.T) {
	kinds := []Kind{KindOf(0), KindOf(1), KindOf(2), KindOf(3), KindOf(4)}

	assert.Equal(t, []Kind{Subscribe, Unsubscribe, Publish, PublishEmpty, Subscribe}, kinds)
	assert.Equal(t, "publish-empty", PublishEmpty.String())
}

func TestTakeReturnsTheCountsAndResets(t *testing.T) {
	var c Counters
	c.Done(Publish)
	c.Done(Publish)
	c.Failed(Publish)
	c.Done(Subscribe)
	c.Missed()
	c.Dropped()

	s := c.Take()

	assert.Equal(t, int64(3), s.Actions())
	assert.Equal(t, int64(1), s.Errors())
	assert.Equal(t, int64(2), s.Done[Publish])
	assert.Equal(t, int64(1), s.Missed)
	assert.Equal(t, int64(1), s.Dropped)
	assert.Equal(t, Second{}, c.Take())
}

func TestSecondAdd(t *testing.T) {
	total := Second{Missed: 1}
	total.Add(Second{
		Done:    [kindCount]int64{1, 2, 3, 4},
		Failed:  [kindCount]int64{0, 0, 1, 0},
		Missed:  2,
		Dropped: 3,
	})

	assert.Equal(t, int64(10), total.Actions())
	assert.Equal(t, int64(1), total.Errors())
	assert.Equal(t, int64(3), total.Missed)
	assert.Equal(t, int64(3), total.Dropped)
}

func TestSucceededLeavesFailedActionsOut(t *testing.T) {
	s := Second{Done: [kindCount]int64{10, 10, 10, 10}, Failed: [kindCount]int64{0, 0, 4, 0}}

	assert.Equal(t, int64(36), s.Succeeded())
	assert.InDelta(t, 0.1, s.ErrorRatio(), 1e-9)
}

func TestErrorRatioOfAnEmptySecondIsZero(t *testing.T) {
	assert.Zero(t, Second{}.ErrorRatio())
}
