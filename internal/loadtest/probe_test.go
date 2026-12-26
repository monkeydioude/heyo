package loadtest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func probeOf(t *testing.T, mux *http.ServeMux) *HTTPProbe {
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return NewHTTPProbe(srv.URL)
}

func TestProbeReadsHealthAndStats(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/heyo/healthcheck", func(w http.ResponseWriter, _ *http.Request) {})
	mux.HandleFunc("/heyo/stats", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"goroutines": 12, "heap_bytes": 2048, "cpu_seconds": 1.5}`))
	})
	p := probeOf(t, mux)

	assert.NoError(t, p.Healthy(context.Background()))
	snap, err := p.Stats(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 12, snap.Goroutines)
	assert.Equal(t, uint64(2048), snap.HeapBytes)
	assert.Equal(t, 1.5, snap.CPUSeconds)
}

func TestProbeOnAnOldHeyoWithoutStats(t *testing.T) {
	p := probeOf(t, http.NewServeMux())

	_, err := p.Stats(context.Background())

	assert.ErrorIs(t, err, ErrNoStats)
}

func TestProbeReportsAnUnhealthyHeyo(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/heyo/healthcheck", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	})

	assert.ErrorContains(t, probeOf(t, mux).Healthy(context.Background()), "503")
}

func TestProbeReportsAStoppedHeyo(t *testing.T) {
	srv := httptest.NewServer(http.NewServeMux())
	srv.Close()

	assert.Error(t, NewHTTPProbe(srv.URL).Healthy(context.Background()))
}
