package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/monkeydioude/heyo/internal/service/runtimestats"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func get(path string, withStats bool) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	restRouting(mux, withStats)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestHealthcheck(t *testing.T) {
	rec := get("/heyo/healthcheck", false)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"health": "OK"}`, rec.Body.String())
}

func TestStatsAreOffByDefault(t *testing.T) {
	rec := get("/heyo/stats", false)

	assert.Equal(t, http.StatusNotFound, rec.Code)
}

func TestStats(t *testing.T) {
	rec := get("/heyo/stats", true)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	var snap runtimestats.Snapshot
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &snap))
	assert.Positive(t, snap.Goroutines)
	assert.Positive(t, snap.HeapBytes)
}

func TestStatsEnabled(t *testing.T) {
	cases := map[string]bool{
		"":      false,
		"0":     false,
		"false": false,
		"yes":   false, // not a boolean for Go: stays off
		"1":     true,
		"true":  true,
	}
	for value, want := range cases {
		t.Run(fmt.Sprintf("HEYO_STATS=%q", value), func(t *testing.T) {
			getenv := func(name string) string {
				if name == statsEnv {
					return value
				}
				return ""
			}

			assert.Equal(t, want, statsEnabled(getenv))
		})
	}
}
