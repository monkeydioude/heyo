package main

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/monkeydioude/heyo/internal/loadtest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultFlags(t *testing.T) {
	opts, err := parseFlags(nil, &bytes.Buffer{})

	require.NoError(t, err)
	assert.Equal(t, "localhost:8022", opts.addr)
	assert.Equal(t, "http://localhost:19393", opts.httpURL)
	assert.Equal(t, loadtest.DefaultConfig().Rate, opts.cfg.Rate)
	assert.Contains(t, opts.cfg.RunID, "loadtest-")
}

func TestFlagsSetRateAndDuration(t *testing.T) {
	opts, err := parseFlags([]string{"-rate", "5000", "-duration", "10m", "-min-rate", "0.8"}, &bytes.Buffer{})

	require.NoError(t, err)
	assert.Equal(t, 5000.0, opts.cfg.Rate)
	assert.Equal(t, 10*time.Minute, opts.cfg.Duration)
	assert.Equal(t, 0.8, opts.cfg.Limits.MinRateRatio)
}

func TestBadFlagsAreReported(t *testing.T) {
	for _, args := range [][]string{{"-rate", "fast"}, {"-rate", "0"}, {"-conns", "0"}} {
		var stderr bytes.Buffer

		_, err := parseFlags(args, &stderr)

		assert.Error(t, err, args)
		assert.NotEmpty(t, stderr.String(), args)
	}
}

func TestExitCodes(t *testing.T) {
	var stderr bytes.Buffer

	assert.Equal(t, exitPass, exitCode(nil, &stderr))
	assert.Equal(t, exitFail, exitCode(&loadtest.Failure{Criterion: loadtest.CritDown}, &stderr))
	assert.Equal(t, exitTrouble, exitCode(errors.New("no heyo"), &stderr))
	assert.Contains(t, stderr.String(), "no heyo")
}
