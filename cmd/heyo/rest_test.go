package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/monkeydioude/heyo/internal/service/runtimestats"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func get(t *testing.T, path string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	restRouting(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestHealthcheck(t *testing.T) {
	rec := get(t, "/heyo/healthcheck")

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"health": "OK"}`, rec.Body.String())
}

func TestStats(t *testing.T) {
	rec := get(t, "/heyo/stats")

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	var snap runtimestats.Snapshot
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &snap))
	assert.Positive(t, snap.Goroutines)
	assert.Positive(t, snap.HeapBytes)
}
