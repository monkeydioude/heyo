package loadtest

import (
	"errors"
	"fmt"
	"time"

	"github.com/monkeydioude/heyo/internal/service/runtimestats"
)

const (
	CritDown     = "heyo down"
	CritDelivery = "delivery"
	CritRate     = "rate not held"
	CritGrowth   = "growth"
	CritErrors   = "errors"
)

type Failure struct {
	Criterion string
	Detail    string
}

func (f *Failure) Error() string {
	return fmt.Sprintf("FAIL [%s]: %s", f.Criterion, f.Detail)
}

type Limits struct {
	MinRateRatio   float64       // share of the set rate that must be kept...
	SlowSeconds    int           // ...except for at most this many seconds in a row
	HealthFailures int           // failed healthchecks in a row that mean heyo is down
	MaxErrorRatio  float64       // share of one second's actions that may fail
	MaxGoroutines  int           // heyo goroutines that must never be passed
	MaxHeapBytes   uint64        // heyo heap that must never be passed
	LeakMargin     int           // goroutines heyo may keep above its level from before the run
	LeakWait       time.Duration // time heyo gets to free them once the run is over
}

func DefaultLimits() Limits {
	return Limits{
		MinRateRatio:   0.9,
		SlowSeconds:    3,
		HealthFailures: 3,
		MaxErrorRatio:  0.01,
		MaxGoroutines:  100_000,
		MaxHeapBytes:   2 << 30,
		LeakMargin:     50,
		LeakWait:       15 * time.Second,
	}
}

func (l Limits) validate() error {
	var errs []error
	if l.MinRateRatio <= 0 || l.MinRateRatio > 1 {
		errs = append(errs, errors.New("min rate ratio must be in (0, 1]"))
	}
	if l.MaxErrorRatio < 0 || l.MaxErrorRatio > 1 {
		errs = append(errs, errors.New("max error ratio must be in [0, 1]"))
	}
	if l.SlowSeconds < 1 || l.HealthFailures < 1 {
		errs = append(errs, errors.New("slow seconds and health failures must be at least 1"))
	}
	if l.MaxGoroutines < 1 || l.MaxHeapBytes < 1 || l.LeakMargin < 0 || l.LeakWait <= 0 {
		errs = append(errs, errors.New("growth limits must be above 0"))
	}
	return errors.Join(errs...)
}

type Sample struct {
	Counts     Second
	HealthErr  error
	Stats      runtimestats.Snapshot
	HasStats   bool
	CPUPercent float64
	Lost       uint64 // acked messages a witness has not received in time
	Duplicates uint64 // messages witnesses got twice, since the start
}

type Judge struct {
	limits    Limits
	target    float64
	slow      int
	unhealthy int
}

func NewJudge(limits Limits, rate float64) *Judge {
	return &Judge{limits: limits, target: rate}
}

func (j *Judge) Check(s Sample) error {
	return firstFailure(
		j.health(s),
		delivery(s.Lost, s.Duplicates),
		j.failed(s.Counts),
		j.rate(s),
		j.ceilings(s),
	)
}

func (j *Judge) health(s Sample) *Failure {
	if s.HealthErr == nil {
		j.unhealthy = 0
		return nil
	}
	j.unhealthy++
	if j.unhealthy < j.limits.HealthFailures {
		return nil
	}
	detail := fmt.Sprintf("healthcheck failed %d times in a row: %v", j.unhealthy, s.HealthErr)
	return &Failure{CritDown, detail}
}

// failed fails on a second where too many actions failed, or on any churn
// stream heyo ended without being asked.
func (j *Judge) failed(c Second) *Failure {
	if c.Dropped > 0 {
		detail := fmt.Sprintf("heyo dropped %d subscriber streams in one second", c.Dropped)
		return &Failure{CritErrors, detail}
	}
	if c.ErrorRatio() > j.limits.MaxErrorRatio {
		detail := fmt.Sprintf("%d of %d actions failed in one second (%.1f%%, limit %.1f%%)",
			c.Errors(), c.Actions(), 100*c.ErrorRatio(), 100*j.limits.MaxErrorRatio)
		return &Failure{CritErrors, detail}
	}
	return nil
}

// rate counts only the actions that succeeded: failing fast is not keeping up.
func (j *Judge) rate(s Sample) *Failure {
	floor := j.target * j.limits.MinRateRatio
	if float64(s.Counts.Succeeded()) >= floor {
		j.slow = 0
		return nil
	}
	j.slow++
	if j.slow < j.limits.SlowSeconds {
		return nil
	}
	detail := fmt.Sprintf(
		"%d successful actions/s for %d s in a row, %.0f wanted (%d slots had no free worker)",
		s.Counts.Succeeded(), j.slow, floor, s.Counts.Missed)
	return &Failure{CritRate, detail}
}

func (j *Judge) ceilings(s Sample) *Failure {
	if !s.HasStats {
		return nil
	}
	if s.Stats.Goroutines > j.limits.MaxGoroutines {
		detail := fmt.Sprintf("heyo has %d goroutines, limit %d",
			s.Stats.Goroutines, j.limits.MaxGoroutines)
		return &Failure{CritGrowth, detail}
	}
	if s.Stats.HeapBytes > j.limits.MaxHeapBytes {
		detail := fmt.Sprintf("heyo heap is %s, limit %s",
			megabytes(s.Stats.HeapBytes), megabytes(j.limits.MaxHeapBytes))
		return &Failure{CritGrowth, detail}
	}
	return nil
}

func delivery(lost, duplicates uint64) *Failure {
	if lost > 0 {
		return &Failure{CritDelivery, fmt.Sprintf("%d acked messages never reached a witness", lost)}
	}
	if duplicates > 0 {
		return &Failure{CritDelivery, fmt.Sprintf("witnesses got %d messages twice", duplicates)}
	}
	return nil
}

func leak(before, after runtimestats.Snapshot, margin int) *Failure {
	if after.Goroutines <= before.Goroutines+margin {
		return nil
	}
	detail := fmt.Sprintf("heyo kept %d goroutines after the run, %d before (margin %d)",
		after.Goroutines, before.Goroutines, margin)
	return &Failure{CritGrowth, detail}
}

func firstFailure(failures ...*Failure) error {
	for _, f := range failures {
		if f != nil {
			return f
		}
	}
	return nil
}

func megabytes(b uint64) string {
	return fmt.Sprintf("%.1fMB", float64(b)/(1<<20))
}
