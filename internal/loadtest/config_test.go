package loadtest

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestDefaultConfigIsValid(t *testing.T) {
	assert.NoError(t, DefaultConfig().Validate())
}

func TestValidateReportsEveryProblem(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Rate = 0
	cfg.Topics = 0
	cfg.LossGrace = cfg.CallTimeout
	cfg.Limits.MinRateRatio = 1.5

	err := cfg.Validate()

	for _, want := range []string{"rate", "topic", "loss grace", "min rate"} {
		assert.ErrorContains(t, err, want)
	}
}

func TestLedgerCapacityCoversAllPublishes(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Rate = 1000
	cfg.Duration = 10 * time.Second

	assert.GreaterOrEqual(t, cfg.ledgerCapacity(), uint64(1000*10/4))
}
