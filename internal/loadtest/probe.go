package loadtest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/monkeydioude/heyo/internal/service/runtimestats"
)

var ErrNoStats = errors.New("heyo has no /heyo/stats endpoint (start it with HEYO_STATS=1)")

type Probe interface {
	Healthy(ctx context.Context) error
	Stats(ctx context.Context) (runtimestats.Snapshot, error)
}

type HTTPProbe struct {
	baseURL string
	client  *http.Client
}

// NewHTTPProbe asks the heyo at baseURL, such as http://localhost:19393.
func NewHTTPProbe(baseURL string) *HTTPProbe {
	return &HTTPProbe{
		baseURL: baseURL,
		client: &http.Client{
			Timeout: time.Second,
		},
	}
}

func (p *HTTPProbe) Healthy(ctx context.Context) error {
	res, err := p.get(ctx, "/heyo/healthcheck")
	if err != nil {
		return err
	}
	return res.Body.Close()
}

func (p *HTTPProbe) Stats(ctx context.Context) (runtimestats.Snapshot, error) {
	var snap runtimestats.Snapshot
	res, err := p.get(ctx, "/heyo/stats")
	if err != nil {
		return snap, err
	}
	defer res.Body.Close()
	err = json.NewDecoder(res.Body).Decode(&snap)
	return snap, err
}

func (p *HTTPProbe) get(ctx context.Context, path string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.baseURL+path, nil)
	if err != nil {
		return nil, err
	}
	res, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode == http.StatusOK {
		return res, nil
	}
	res.Body.Close()
	if res.StatusCode == http.StatusNotFound && path == "/heyo/stats" {
		return nil, ErrNoStats
	}
	return nil, fmt.Errorf("%s answered %s", path, res.Status)
}
