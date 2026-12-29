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

const defaultPublicCacheTTL = 30 * time.Second

type cacheEntry struct {
	body      []byte
	etag      string
	expiresAt time.Time
}

// responseCache is a small in-memory TTL cache for serialized public snapshot
// responses. It isolates public status traffic from the database and prober.
type responseCache struct {
	ttl     time.Duration
	now     func() time.Time
	mu      sync.Mutex
	entries map[string]cacheEntry
}

func newResponseCache(ttl time.Duration) *responseCache {
	if ttl <= 0 {
		ttl = defaultPublicCacheTTL
	}
	return &responseCache{
		ttl:     ttl,
		now:     time.Now,
		entries: make(map[string]cacheEntry),
	}
}

// getOrLoad returns a cached body/etag or invokes load and caches the result.
func (c *responseCache) getOrLoad(ctx context.Context, key string, load func(context.Context) ([]byte, error)) ([]byte, string, error) {
	c.mu.Lock()
	if e, ok := c.entries[key]; ok && c.now().Before(e.expiresAt) {
		c.mu.Unlock()
		return e.body, e.etag, nil
	}
	c.mu.Unlock()

	body, err := load(ctx)
	if err != nil {
		return nil, "", err
	}
	etag := computeETag(body)

	c.mu.Lock()
	c.entries[key] = cacheEntry{body: body, etag: etag, expiresAt: c.now().Add(c.ttl)}
	c.mu.Unlock()
	return body, etag, nil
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
