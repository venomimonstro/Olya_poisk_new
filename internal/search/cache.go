package search

import (
	"container/list"
	"crypto/sha256"
	"encoding/json"
	"strings"
	"sync"
	"time"
)

const (
	candidateCacheTTL     = 8 * time.Second
	candidateCacheEntries = 32
	candidateCacheBytes   = 2 << 20
)

type cacheKey [sha256.Size]byte

// Hash the complete parsed query, including clause order, phrases, exclusions
// and site. No raw query strings or user identifiers are retained in the cache.
func candidateKey(p Plan) cacheKey {
	// Plan contains only strings, booleans and slices; encoding cannot fail.
	encoded, _ := json.Marshal(p)
	return sha256.Sum256(encoded)
}

type candidateEntry struct {
	key     cacheKey
	batches [][]Hit
	started time.Time
	bytes   int
}

// candidateCache holds immutable retrieval batches, not authorization or
// ranked output. Readers can use them outside the lock even after eviction.
// The byte budget counts owned string bytes and conservative per-row overhead;
// it is not a process-wide heap limit.
type candidateCache struct {
	mu      sync.Mutex
	entries map[cacheKey]*list.Element
	lru     list.List
	bytes   int
}

func newCandidateCache() *candidateCache {
	return &candidateCache{entries: make(map[cacheKey]*list.Element)}
}

func (c *candidateCache) remove(el *list.Element) {
	e := el.Value.(*candidateEntry)
	delete(c.entries, e.key)
	c.bytes -= e.bytes
	c.lru.Remove(el)
}

func (c *candidateCache) purge(now time.Time) {
	for el := c.lru.Back(); el != nil; {
		prev := el.Prev()
		e := el.Value.(*candidateEntry)
		if now.Sub(e.started) >= candidateCacheTTL {
			c.remove(el)
		}
		el = prev
	}
}

func (c *candidateCache) get(key cacheKey, now time.Time) ([][]Hit, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.purge(now)
	el := c.entries[key]
	if el == nil || now.Before(el.Value.(*candidateEntry).started) {
		return nil, false
	}
	c.lru.MoveToFront(el)
	return el.Value.(*candidateEntry).batches, true
}

// put admits only complete, bounded batches. Never extend an entry's TTL on
// reads, or let a slower older request replace a more recent observation.
func (c *candidateCache) put(key cacheKey, batches [][]Hit, started, now time.Time) {
	if len(batches) == 0 || len(batches) > 3 || now.Before(started) || now.Sub(started) >= candidateCacheTTL {
		return
	}
	size, rows := 256, 0
	for _, batch := range batches {
		if len(batch) > 100 {
			return
		}
		for _, h := range batch {
			if !safeHit(h) {
				return
			}
			rows++
			size += 128 + len(h.Host) + len(h.URL) + len(h.Title) + len(h.Snippet)
			if size > candidateCacheBytes {
				return
			}
		}
	}
	if rows == 0 {
		return
	}
	// Clone strings as well as slices so small substrings cannot retain an
	// unbounded response buffer. Only the cache owns these immutable batches.
	owned := make([][]Hit, len(batches))
	for i, batch := range batches {
		owned[i] = make([]Hit, len(batch))
		for j, h := range batch {
			h.Host = strings.Clone(h.Host)
			h.URL = strings.Clone(h.URL)
			h.Title = strings.Clone(h.Title)
			h.Snippet = strings.Clone(h.Snippet)
			owned[i][j] = h
		}
	}
	// Copy outside the global cache mutex; recheck insertion order under lock.
	c.mu.Lock()
	defer c.mu.Unlock()
	c.purge(now)
	if el := c.entries[key]; el != nil {
		if !started.After(el.Value.(*candidateEntry).started) {
			return
		}
		c.remove(el)
	}
	for c.lru.Len() >= candidateCacheEntries || c.bytes+size > candidateCacheBytes {
		c.remove(c.lru.Back())
	}
	c.entries[key] = c.lru.PushFront(&candidateEntry{key: key, batches: owned, started: started, bytes: size})
	c.bytes += size
}
