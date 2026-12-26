// Package runtimestats reads how the heyo process is doing: goroutines,
// memory and CPU time. It backs the /heyo/stats endpoint.
package runtimestats

import (
	"runtime"
	"runtime/metrics"
)

const (
	heapMetric = "/memory/classes/heap/objects:bytes"
	sysMetric  = "/memory/classes/total:bytes"
)

type Snapshot struct {
	Goroutines int     `json:"goroutines"`
	HeapBytes  uint64  `json:"heap_bytes"`
	SysBytes   uint64  `json:"sys_bytes"`
	CPUSeconds float64 `json:"cpu_seconds"`
}

func Read() Snapshot {
	mem := []metrics.Sample{
		{Name: heapMetric},
		{Name: sysMetric},
	}
	metrics.Read(mem)
	return Snapshot{
		Goroutines: runtime.NumGoroutine(),
		HeapBytes:  uint64Of(mem[0]),
		SysBytes:   uint64Of(mem[1]),
		CPUSeconds: cpuSeconds(),
	}
}

func uint64Of(s metrics.Sample) uint64 {
	if s.Value.Kind() != metrics.KindUint64 {
		return 0
	}
	return s.Value.Uint64()
}
