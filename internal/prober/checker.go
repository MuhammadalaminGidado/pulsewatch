package prober

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"
)

// Target is the minimal monitor information the prober needs to run a check.
type Target struct {
	ID              uuid.UUID
	URL             string
	TimeoutMs       int
	IntervalSeconds int
}

// CheckResult is the outcome of a single probe.
type CheckResult struct {
	MonitorID      uuid.UUID
	StatusCode     *int
	ResponseTimeMs int
	IsUp           bool
	Error          string
	CheckedAt      time.Time
	// Manual is true when the probe came from an explicit "Check now" action.
	// The incident state machine uses it to resolve an open incident on the
	// first successful manual check instead of waiting for the full streak.
	Manual bool
}

// Checker performs HTTP probes.
type Checker struct {
	client *http.Client
	now    func() time.Time
}

// maxRedirects caps how many redirects a probe follows before giving up.
const maxRedirects = 5

// NewChecker returns a Checker using a shared HTTP client tuned for a small
// worker pool: enough idle connections per host to avoid churn across
// concurrent probes, and a bounded redirect chain. Timeouts are controlled per
// call through the context.
func NewChecker() *Checker {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns = 100
	transport.MaxIdleConnsPerHost = 16
	transport.IdleConnTimeout = 90 * time.Second

	client := &http.Client{
		Transport: transport,
		CheckRedirect: func(_ *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return fmt.Errorf("stopped after %d redirects", maxRedirects)
			}
			return nil
		},
	}
	return &Checker{
		client: client,
		now:    time.Now,
	}
}

const maxErrorLength = 500

// Check probes target. Upstream status codes 200–399 count as up; any other
// status or transport error counts as down. The caller controls the deadline
// with ctx.
func (c *Checker) Check(ctx context.Context, target Target) CheckResult {
	start := c.now()
	result := CheckResult{
		MonitorID: target.ID,
		CheckedAt: start,
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.URL, nil)
	if err != nil {
		result.ResponseTimeMs = elapsedMs(start, c.now())
		result.Error = truncate(fmt.Sprintf("build request: %v", err), maxErrorLength)
		return result
	}
	req.Header.Set("User-Agent", "PulseWatch/1.0 (+https://github.com/MuhammadalaminGidado/pulsewatch)")

	resp, err := c.client.Do(req)
	if err != nil {
		result.ResponseTimeMs = elapsedMs(start, c.now())
		result.Error = truncate(err.Error(), maxErrorLength)
		return result
	}
	defer resp.Body.Close()

	// Drain a bounded amount so connections can be reused without reading
	// unbounded bodies.
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	result.CheckedAt = c.now()
	result.ResponseTimeMs = elapsedMs(start, result.CheckedAt)
	code := resp.StatusCode
	result.StatusCode = &code
	if code >= 200 && code < 400 {
		result.IsUp = true
	} else {
		result.Error = fmt.Sprintf("unexpected status %d", code)
	}
	return result
}

func elapsedMs(start, end time.Time) int {
	ms := end.Sub(start).Milliseconds()
	if ms < 0 {
		return 0
	}
	return int(ms)
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}
