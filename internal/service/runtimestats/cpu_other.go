//go:build !unix

package runtimestats

func cpuSeconds() float64 {
	return 0
}
