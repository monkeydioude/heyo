package runtimestats

import (
	"runtime/metrics"
	"testing"

	"github.com/stretchr/testify/assert"
)

func burnCPU() int {
	sum := 0
	for i := 0; i < 50_000_000; i++ {
		sum += i % 7
	}
	return sum
}

func TestReadDescribesTheProcess(t *testing.T) {
	burnCPU()

	snap := Read()

	assert.Positive(t, snap.Goroutines)
	assert.Positive(t, snap.HeapBytes)
	assert.GreaterOrEqual(t, snap.SysBytes, snap.HeapBytes)
	assert.Positive(t, snap.CPUSeconds)
}

func TestUnknownMetricReadsAsZero(t *testing.T) {
	unknown := []metrics.Sample{{Name: "/no/such/metric:bytes"}}
	metrics.Read(unknown)

	assert.Zero(t, uint64Of(unknown[0]))
}
