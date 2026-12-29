package prober

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestCheckerUp(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("expected a User-Agent header")
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	c := NewChecker()
	res := c.Check(context.Background(), Target{ID: uuid.New(), URL: srv.URL, TimeoutMs: 1000})

	if !res.IsUp {
		t.Fatalf("expected up, got error %q", res.Error)
	}
	if res.StatusCode == nil || *res.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %v", res.StatusCode)
	}
	if res.Error != "" {
		t.Fatalf("expected no error, got %q", res.Error)
	}
	if res.ResponseTimeMs < 0 {
		t.Fatalf("response time must be non-negative, got %d", res.ResponseTimeMs)
	}
	if res.CheckedAt.IsZero() {
		t.Fatal("expected CheckedAt to be set")
	}
}

func TestCheckerServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	res := NewChecker().Check(context.Background(), Target{URL: srv.URL})
	if res.IsUp {
		t.Fatal("expected 500 to be down")
	}
	if res.StatusCode == nil || *res.StatusCode != 500 {
		t.Fatalf("expected status 500, got %v", res.StatusCode)
	}
	if !strings.Contains(res.Error, "500") {
		t.Fatalf("expected error to mention status, got %q", res.Error)
	}
}

func TestCheckerStopsRedirectLoop(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/loop", http.StatusFound)
	}))
	defer srv.Close()

	res := NewChecker().Check(context.Background(), Target{URL: srv.URL + "/loop"})
	if res.IsUp {
		t.Fatal("expected redirect loop to be down")
	}
	if !strings.Contains(res.Error, "redirects") {
		t.Fatalf("expected error to mention redirects, got %q", res.Error)
	}
}

func TestCheckerRedirectFollowed(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/old", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/new", http.StatusFound)
	})
	mux.HandleFunc("/new", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	res := NewChecker().Check(context.Background(), Target{URL: srv.URL + "/old"})
	if !res.IsUp {
		t.Fatalf("expected redirect to final 204 to be up, got %q", res.Error)
	}
	if res.StatusCode == nil || *res.StatusCode != http.StatusNoContent {
		t.Fatalf("expected final status 204, got %v", res.StatusCode)
	}
}

func TestCheckerTimeout(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer func() {
		close(release)
		srv.Close()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	start := time.Now()
	res := NewChecker().Check(ctx, Target{URL: srv.URL})
	elapsed := time.Since(start)

	if res.IsUp {
		t.Fatal("expected timed-out probe to be down")
	}
	if res.StatusCode != nil {
		t.Fatalf("expected no status code on timeout, got %v", *res.StatusCode)
	}
	if res.Error == "" {
		t.Fatal("expected timeout error message")
	}
	if elapsed > time.Second {
		t.Fatalf("check did not respect context deadline: took %v", elapsed)
	}
}

func TestCheckerConnectionRefused(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()

	res := NewChecker().Check(context.Background(), Target{URL: url})
	if res.IsUp {
		t.Fatal("expected connection refused to be down")
	}
	if res.StatusCode != nil {
		t.Fatalf("expected nil status, got %v", *res.StatusCode)
	}
	if res.Error == "" {
		t.Fatal("expected transport error message")
	}
}

func TestCheckerTruncatesLongErrors(t *testing.T) {
	long := strings.Repeat("x", maxErrorLength+100)
	if got := truncate(long, maxErrorLength); len(got) != maxErrorLength {
		t.Fatalf("expected length %d, got %d", maxErrorLength, len(got))
	}
	_ = long
}
