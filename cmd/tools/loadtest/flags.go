package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/monkeydioude/heyo/internal/loadtest"
)

type options struct {
	addr    string
	httpURL string
	conns   int
	cfg     loadtest.Config
}

// parseFlags reads the options. Errors are already printed to stderr.
func parseFlags(args []string, stderr io.Writer) (options, error) {
	opts := options{cfg: loadtest.DefaultConfig()}
	fs := flag.NewFlagSet("loadtest", flag.ContinueOnError)
	fs.SetOutput(stderr)
	registerFlags(fs, &opts)
	if err := fs.Parse(args); err != nil {
		return opts, err
	}
	if err := checkOptions(opts); err != nil {
		fmt.Fprintln(stderr, err)
		return opts, err
	}
	return opts, nil
}

func registerFlags(fs *flag.FlagSet, o *options) {
	c, l := &o.cfg, &o.cfg.Limits
	fs.StringVar(&o.addr, "addr", "localhost:8022", "heyo gRPC address")
	fs.StringVar(&o.httpURL, "http", "http://localhost:19393", "heyo REST address, for healthcheck and stats")
	fs.IntVar(&o.conns, "conns", 4, "gRPC connections to heyo")
	fs.StringVar(&c.RunID, "run-id", fmt.Sprintf("loadtest-%d", time.Now().Unix()), "prefix of topic and client names")
	fs.Float64Var(&c.Rate, "rate", c.Rate, "actions per second, the four kinds together")
	fs.DurationVar(&c.Duration, "duration", c.Duration, "how long the load lasts")
	fs.IntVar(&c.Topics, "topics", c.Topics, "busy topics")
	fs.IntVar(&c.Witnesses, "witnesses", c.Witnesses, "witnesses per topic")
	fs.IntVar(&c.Subscribers, "subscribers", c.Subscribers, "churning subscribers alive at a time")
	fs.IntVar(&c.PayloadSize, "payload", c.PayloadSize, "bytes per message")
	fs.IntVar(&c.Workers, "workers", c.Workers, "actions in flight at most")
	fs.DurationVar(&c.CallTimeout, "timeout", c.CallTimeout, "deadline of one publish, and of opening one subscription")
	fs.DurationVar(&c.LossGrace, "loss-grace", c.LossGrace, "time a witness has to receive an acked message")
	fs.Float64Var(&l.MinRateRatio, "min-rate", l.MinRateRatio, "share of the rate that must be kept")
	fs.Float64Var(&l.MaxErrorRatio, "max-errors", l.MaxErrorRatio, "share of one second's actions that may fail (0: none)")
	fs.IntVar(&l.SlowSeconds, "slow-seconds", l.SlowSeconds, "seconds in a row under min-rate that fail the run")
	fs.IntVar(&l.MaxGoroutines, "max-goroutines", l.MaxGoroutines, "heyo goroutines that fail the run")
	fs.Uint64Var(&l.MaxHeapBytes, "max-heap", l.MaxHeapBytes, "heyo heap bytes that fail the run")
	fs.IntVar(&l.LeakMargin, "leak-margin", l.LeakMargin, "goroutines heyo may keep after the run")
}

func checkOptions(o options) error {
	if o.conns < 1 {
		return errors.New("at least 1 connection is needed")
	}
	return o.cfg.Validate()
}
