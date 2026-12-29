package httpapi

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MuhammadalaminGidado/pulsewatch/internal/snapshots"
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

func TestResponseCacheCoalescesConcurrentLoads(t *testing.T) {
	c := newResponseCache(time.Minute)

	var loads atomic.Int32
	release := make(chan struct{})
	load := func(context.Context) ([]byte, error) {
		loads.Add(1)
		<-release
		return []byte(`{"ok":true}`), nil
	}

	const callers = 8
	var wg sync.WaitGroup
	results := make([]string, callers)
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			body, _, err := c.getOrLoad(context.Background(), "hot", load)
			if err != nil {
				t.Errorf("caller %d: %v", i, err)
				return
			}
			results[i] = string(body)
		}(i)
	}

	// Give every goroutine time to enter getOrLoad before releasing the load.
	time.Sleep(20 * time.Millisecond)
	close(release)
	wg.Wait()

	if got := loads.Load(); got != 1 {
		t.Fatalf("expected 1 shared load, got %d", got)
	}
	for i, body := range results {
		if body != `{"ok":true}` {
			t.Errorf("caller %d got %q", i, body)
		}
	}
}

func TestResponseCacheCachesNotFoundBriefly(t *testing.T) {
	c := newResponseCache(time.Minute)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return now }

	loads := 0
	load := func(context.Context) ([]byte, error) {
		loads++
		return nil, snapshots.ErrNotFound
	}

	for i := 0; i < 3; i++ {
		if _, _, err := c.getOrLoad(context.Background(), "missing", load); !errors.Is(err, snapshots.ErrNotFound) {
			t.Fatalf("expected not found, got %v", err)
		}
	}
	if loads != 1 {
		t.Fatalf("expected not-found result to be cached, load called %d times", loads)
	}

	// After the negative TTL the loader runs again.
	now = now.Add(negativeCacheTTL + time.Second)
	if _, _, err := c.getOrLoad(context.Background(), "missing", load); !errors.Is(err, snapshots.ErrNotFound) {
		t.Fatalf("expected not found after TTL, got %v", err)
	}
	if loads != 2 {
		t.Fatalf("expected reload after negative TTL, load called %d times", loads)
	}
}

func TestResponseCacheEvictsExpiredAndOldest(t *testing.T) {
	c := newResponseCache(time.Minute)
	c.maxEntries = 3
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return now }

	load := func(context.Context) ([]byte, error) { return []byte(`{"ok":true}`), nil }
	for _, key := range []string{"a", "b", "c"} {
		if _, _, err := c.getOrLoad(context.Background(), key, load); err != nil {
			t.Fatal(err)
		}
		now = now.Add(time.Second)
	}

	// Expire "a" and add a fourth entry: the expired one is swept first.
	now = now.Add(2 * time.Minute)
	if _, _, err := c.getOrLoad(context.Background(), "d", load); err != nil {
		t.Fatal(err)
	}
	if len(c.entries) > c.maxEntries {
		t.Fatalf("cache grew past cap: %d entries", len(c.entries))
	}
	if _, ok := c.entries["a"]; ok {
		t.Fatal("expected expired entry to be evicted")
	}

	// Keep adding entries; the map must never exceed the cap.
	for i := 0; i < 20; i++ {
		now = now.Add(time.Second)
		if _, _, err := c.getOrLoad(context.Background(), "key-"+string(rune('a'+i)), load); err != nil {
			t.Fatal(err)
		}
		if len(c.entries) > c.maxEntries {
			t.Fatalf("cache grew past cap: %d entries", len(c.entries))
		}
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
