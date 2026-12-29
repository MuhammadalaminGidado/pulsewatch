package httpapi

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestResponseCacheTTLAndErrors(t *testing.T) {
	c := newResponseCache(time.Minute)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return now }

	loads := 0
	load := func(context.Context) ([]byte, error) {
		loads++
		if loads == 1 {
			return []byte(`{"version":1}`), nil
		}
		return []byte(`{"version":2}`), nil
	}

	body, etag, err := c.getOrLoad(context.Background(), "key", load)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != `{"version":1}` || etag != computeETag([]byte(`{"version":1}`)) {
		t.Fatalf("unexpected first load: %s %s", body, etag)
	}

	// Within TTL: served from cache without calling load.
	now = now.Add(30 * time.Second)
	body2, etag2, err := c.getOrLoad(context.Background(), "key", load)
	if err != nil {
		t.Fatal(err)
	}
	if loads != 1 {
		t.Fatalf("expected cached response, load called %d times", loads)
	}
	if string(body2) != string(body) || etag2 != etag {
		t.Fatalf("cached response changed: %s %s", body2, etag2)
	}

	// After TTL: loader is invoked again and etag changes.
	now = now.Add(31 * time.Second)
	body3, etag3, err := c.getOrLoad(context.Background(), "key", load)
	if err != nil {
		t.Fatal(err)
	}
	if loads != 2 {
		t.Fatalf("expected reload after TTL, load called %d times", loads)
	}
	if string(body3) != `{"version":2}` || etag3 == etag {
		t.Fatalf("expected refreshed response with new etag, got %s %s", body3, etag3)
	}

	// Errors are not cached.
	errLoads := 0
	failing := func(context.Context) ([]byte, error) {
		errLoads++
		return nil, errors.New("boom")
	}
	for i := 0; i < 2; i++ {
		if _, _, err := c.getOrLoad(context.Background(), "err", failing); err == nil {
			t.Fatal("expected error")
		}
	}
	if errLoads != 2 {
		t.Fatalf("load errors must not be cached, load called %d times", errLoads)
	}
}

func TestResponseCacheDefaultTTL(t *testing.T) {
	c := newResponseCache(0)
	if c.ttl != defaultPublicCacheTTL {
		t.Fatalf("expected default TTL %v, got %v", defaultPublicCacheTTL, c.ttl)
	}
}

func TestETagHelpers(t *testing.T) {
	a := computeETag([]byte("alpha"))
	b := computeETag([]byte("alpha"))
	c := computeETag([]byte("beta"))
	if a != b {
		t.Fatal("etag must be deterministic")
	}
	if a == c {
		t.Fatal("different bodies must produce different etags")
	}
	if !etagMatches(a, a) {
		t.Fatal("exact etag should match")
	}
	if !etagMatches("W/"+a, a) {
		t.Fatal("weak etag should match")
	}
	if !etagMatches(`"nope", `+a, a) {
		t.Fatal("etag list should match")
	}
	if !etagMatches("*", a) {
		t.Fatal("wildcard should match")
	}
	if etagMatches(`"nope"`, a) || etagMatches("", a) {
		t.Fatal("mismatched or empty If-None-Match should not match")
	}
}
