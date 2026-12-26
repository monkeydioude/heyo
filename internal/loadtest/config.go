package loadtest

import (
	"errors"
	"time"
)

type Config struct {
	RunID       string        // prefixes topic and client names so runs never mix
	Rate        float64       // actions per second, the four kinds together
	Duration    time.Duration // how long the load lasts
	Topics      int           // topics that get subscribers and publishes
	Witnesses   int           // witnesses per topic
	Subscribers int           // churning subscribers alive at a time, on average
	PayloadSize int           // bytes in each published message
	Workers     int           // actions that may be in flight at once
	CallTimeout time.Duration // deadline of one publish, and of opening one subscription
	LossGrace   time.Duration // time a witness has to receive an acked message
	Limits      Limits
}

func DefaultConfig() Config {
	return Config{
		RunID:       "loadtest",
		Rate:        2000,
		Duration:    30 * time.Second,
		Topics:      8,
		Witnesses:   1,
		Subscribers: 200,
		PayloadSize: 64,
		Workers:     256,
		CallTimeout: 5 * time.Second,
		LossGrace:   10 * time.Second,
		Limits:      DefaultLimits(),
	}
}

func (c Config) Validate() error {
	var errs []error
	check := func(ok bool, msg string) {
		if !ok {
			errs = append(errs, errors.New(msg))
		}
	}
	check(c.RunID != "", "run id must not be empty")
	check(c.Rate > 0, "rate must be above 0")
	check(c.Duration > 0, "duration must be above 0")
	check(c.Topics >= 1, "at least 1 topic is needed")
	check(c.Witnesses >= 1, "at least 1 witness per topic is needed")
	check(c.Subscribers >= 0, "subscribers must not be negative")
	check(c.PayloadSize >= 0, "payload size must not be negative")
	check(c.Workers >= 1, "at least 1 worker is needed")
	check(c.CallTimeout > 0, "call timeout must be above 0")
	check(c.LossGrace > c.CallTimeout, "loss grace must be longer than the call timeout")
	errs = append(errs, c.Limits.validate())
	return errors.Join(errs...)
}

func (c Config) ledgerCapacity() uint64 {
	return uint64(c.Rate*c.Duration.Seconds())/uint64(kindCount) + 4096
}

func (c Config) lossGraceSeconds() int {
	return max(1, int(c.LossGrace/time.Second))
}
