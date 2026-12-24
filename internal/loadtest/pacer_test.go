package loadtest

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time          { return c.now }
func (c *fakeClock) Advance(d time.Duration) { c.now = c.now.Add(d) }

func TestPacerHandsOutSlotsAtTheRate(t *testing.T) {
	clock := &fakeClock{now: time.Unix(0, 0)}
	p := NewPacer(1000, clock.Now)

	assert.Zero(t, p.Due())
	clock.Advance(5 * time.Millisecond)
	assert.Equal(t, uint64(5), p.Due())
	assert.Zero(t, p.Due(), "the same slots are not handed out twice")
	clock.Advance(time.Second)
	assert.Equal(t, uint64(1000), p.Due())
}

func TestPacerCatchesUpAfterAPause(t *testing.T) {
	clock := &fakeClock{now: time.Unix(0, 0)}
	p := NewPacer(200, clock.Now)

	clock.Advance(3 * time.Second)

	assert.Equal(t, uint64(600), p.Due())
}
