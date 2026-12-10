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
	candidateCacheEntries = 64
	candidateCacheBytes   = 4 << 20
 candidateEntryBytes = 2 << 20
 hotCacheTTL = 30*time.Second
 hotCacheReads = 3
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
 reads int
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
		if now.Sub(e.started) >= entryTTL(e) {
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
	e:=el.Value.(*candidateEntry)
 if e.reads<hotCacheReads{e.reads++}
 c.lru.MoveToFront(el)
 return e.batches,true
}

// put admits only complete, bounded batches. Promotion never changes the
// observation timestamp. A slower older request cannot replace a newer one.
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
			if size > candidateEntryBytes {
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
		// Prefer evicting cold entries, without allowing hot entries to
 // grow beyond the same absolute memory and count budgets.
 victim:=c.lru.Back()
 for el:=victim;el!=nil;el=el.Prev(){if el.Value.(*candidateEntry).reads<hotCacheReads{victim=el;break}}
 c.remove(victim)
	}
	c.entries[key] = c.lru.PushFront(&candidateEntry{key: key, batches: owned, started: started, bytes: size})
	c.bytes += size
}

// Promotion is based on repeated reads of the same hashed plan, never user IDs.
// TTL is measured from the original backend observation, not the last read.
func entryTTL(e *candidateEntry)time.Duration{if e.reads>=hotCacheReads{return hotCacheTTL};return candidateCacheTTL}
