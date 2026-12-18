// Package runtimestats reads how the heyo process is doing: goroutines,
// memory and CPU time. It backs the /heyo/stats endpoint.
package runtimestats

import "runtime"

type Snapshot struct {
	Goroutines int     `json:"goroutines"`
	HeapBytes  uint64  `json:"heap_bytes"`
	SysBytes   uint64  `json:"sys_bytes"`
	CPUSeconds float64 `json:"cpu_seconds"`
}

func Read() Snapshot {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	return Snapshot{
		Goroutines: runtime.NumGoroutine(),
		HeapBytes:  mem.HeapAlloc,
		SysBytes:   mem.Sys,
		CPUSeconds: cpuSeconds(),
	}
}
