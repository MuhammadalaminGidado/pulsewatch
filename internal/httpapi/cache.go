package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultPublicCacheTTL = 30 * time.Second
	// negativeCacheTTL bounds how long a not-found lookup is remembered so
	// requests for unknown slugs do not reach PostgreSQL on every call.
	negativeCacheTTL = 5 * time.Second
	// defaultCacheMaxEntries caps the memory used by cached public responses.
	defaultCacheMaxEntries = 1024
	// cacheLoadTimeout bounds a shared database load.
	cacheLoadTimeout = 15 * time.Second
)

type cacheEntry struct {
	body      []byte
	etag      string
	expiresAt time.Time
	// err is set for cached not-found lookups (negative cache).
	err error
}

// inflightLoad lets concurrent misses for the same key share one load.
type inflightLoad struct {
	done chan struct{}
	body []byte
	etag string
	err  error
}

// responseCache is a small in-memory TTL cache for serialized public snapshot
// responses. It isolates public status traffic from the database and prober.
type responseCache struct {
	ttl        time.Duration
	now        func() time.Time
	mu         sync.Mutex
	entries    map[string]cacheEntry
	inflight   map[string]*inflightLoad
	maxEntries int
}

func newResponseCache(ttl time.Duration) *responseCache {
	if ttl <= 0 {
		ttl = defaultPublicCacheTTL
	}
	return &responseCache{
		ttl:        ttl,
		now:        time.Now,
		entries:    make(map[string]cacheEntry),
		inflight:   make(map[string]*inflightLoad),
		maxEntries: defaultCacheMaxEntries,
	}
}

// getOrLoad returns a cached body/etag or invokes load and caches the result.
// Concurrent misses for the same key share a single load, not-found errors are
// cached briefly, and the entry map is kept bounded.
func (c *responseCache) getOrLoad(ctx context.Context, key string, load func(context.Context) ([]byte, error)) ([]byte, string, error) {
	c.mu.Lock()
	if e, ok := c.entries[key]; ok && c.now().Before(e.expiresAt) {
		c.mu.Unlock()
		return e.body, e.etag, e.err
	}
	if f, ok := c.inflight[key]; ok {
		c.mu.Unlock()
		<-f.done
		return f.body, f.etag, f.err
	}
	f := &inflightLoad{done: make(chan struct{})}
	c.inflight[key] = f
	c.mu.Unlock()

	// Detach from the first caller's request context so a client disconnect
	// does not fail the load for other callers waiting on the same key.
	loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cacheLoadTimeout)
	body, err := load(loadCtx)
	cancel()

	var etag string
	if err == nil {
		etag = computeETag(body)
	}

	c.mu.Lock()
	delete(c.inflight, key)
	f.body, f.etag, f.err = body, etag, err
	if err == nil || isNotFound(err) {
		ttl := c.ttl
		if err != nil && negativeCacheTTL < ttl {
			ttl = negativeCacheTTL
		}
		c.entries[key] = cacheEntry{
			body:      body,
			etag:      etag,
			err:       err,
			expiresAt: c.now().Add(ttl),
		}
		c.evictLocked(c.now())
	}
	c.mu.Unlock()
	close(f.done)

	return body, etag, err
}

// evictLocked drops expired entries once the cache is over capacity, then
// removes soonest-to-expire entries if it is still over the cap.
func (c *responseCache) evictLocked(now time.Time) {
	if len(c.entries) <= c.maxEntries {
		return
	}
	for k, e := range c.entries {
		if !now.Before(e.expiresAt) {
			delete(c.entries, k)
		}
	}
	for len(c.entries) > c.maxEntries {
		var oldestKey string
		var oldest time.Time
		first := true
		for k, e := range c.entries {
			if first || e.expiresAt.Before(oldest) {
				oldestKey, oldest, first = k, e.expiresAt, false
			}
		}
		delete(c.entries, oldestKey)
	}
}

func computeETag(body []byte) string {
	sum := sha256.Sum256(body)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}

func etagMatches(ifNoneMatch, etag string) bool {
	for _, part := range strings.Split(ifNoneMatch, ",") {
		candidate := strings.TrimSpace(part)
		candidate = strings.TrimPrefix(candidate, "W/")
		if candidate == etag || candidate == "*" {
			return true
		}
	}
	return false
}

func (s *Server) servePublicJSON(w http.ResponseWriter, r *http.Request, key string, load func(context.Context) ([]byte, error)) {
	body, etag, err := s.publicCache.getOrLoad(r.Context(), key, load)
	if err != nil {
		if isNotFound(err) {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "could not load status")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age="+strconv.Itoa(int(s.publicCache.ttl.Seconds())))
	w.Header().Set("ETag", etag)
	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}
