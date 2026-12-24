package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/monkeydioude/heyo/internal/consts"
	"github.com/monkeydioude/heyo/internal/service/runtimestats"
	"github.com/oklog/run"
)

func healthcheck(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("{\"health\": \"OK\"}"))
}

// stats tells how heyo is doing: goroutines, memory and CPU time.
func stats(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(runtimestats.Read()); err != nil {
		log.Println("[ERR ] failed to write stats:", err)
	}
}

// statsEnv turns /heyo/stats on. It is off by default: the endpoint shows
// heyo's internals to anyone who reaches the REST port, so it is meant for
// test benches such as make loadtest, not for production.
const statsEnv = "HEYO_STATS"

func statsEnabled(getenv func(string) string) bool {
	on, err := strconv.ParseBool(getenv(statsEnv))
	return err == nil && on
}

func restRouting(mux *http.ServeMux, withStats bool) {
	mux.HandleFunc("/heyo/healthcheck", healthcheck)
	if withStats {
		mux.HandleFunc("/heyo/stats", stats)
	}
}

func restServer(runGroup *run.Group, withStats bool) {
	mux := http.NewServeMux()
	restRouting(mux, withStats)
	if withStats {
		log.Printf("[WARN] /heyo/stats is on (%s): do not use in production", statsEnv)
	}
	server := &http.Server{
		Addr:              fmt.Sprintf(":%s", consts.RestPort),
		ReadTimeout:       3 * time.Second,
		WriteTimeout:      3 * time.Second,
		IdleTimeout:       30 * time.Second,
		ReadHeaderTimeout: 2 * time.Second,
		Handler:           mux,
	}
	runGroup.Add(func() error {
		log.Println("[INFO] API starting on", consts.RestPort)
		return server.ListenAndServe()
	}, func(_ error) {
		log.Println("[INFO] closing API server")
		if err := server.Close(); err != nil {
			log.Println("[ERR ] ailed to stop web server", "err", err)
		}
	})
}
