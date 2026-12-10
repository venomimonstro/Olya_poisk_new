package search

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/venomimonstro/Olya_poisk_new/internal/publication"
)

func TestCandidateCacheLifetimeAndOwnership(t *testing.T) {
	c := newCandidateCache()
	now := time.Now()
	key := cacheKey{1}
	rows := [][]Hit{{rankHit(1, 1, "one.example", "first")}}
	c.put(key, rows, now, now)
	rows[0][0].Title = "mutated"
	got, ok := c.get(key, now.Add(time.Second))
	if !ok || got[0][0].Title != "first" {
		t.Fatal(got, ok)
	}
	c.put(key, rows, now.Add(-time.Second), now.Add(time.Second))
	got, ok = c.get(key, now.Add(7*time.Second))
	if !ok || got[0][0].Title != "first" {
		t.Fatal(got, ok)
	}
	if _, ok = c.get(key, now.Add(candidateCacheTTL)); ok || c.bytes != 0 {
		t.Fatal("expired entry")
	}
}

func TestCandidateCacheBounds(t *testing.T) {
	c := newCandidateCache()
	now := time.Now()
	rows := [][]Hit{{rankHit(1, 1, "one.example", "first")}}
	for i := 0; i < candidateCacheEntries; i++ {
		c.put(cacheKey{byte(i)}, rows, now, now)
	}
	c.get(cacheKey{0}, now)
	c.put(cacheKey{200}, rows, now, now)
	if _, ok := c.get(cacheKey{1}, now); ok {
		t.Fatal("LRU not evicted")
	}
	if _, ok := c.get(cacheKey{0}, now); !ok {
		t.Fatal("recent entry evicted")
	}
	big := make([]Hit, 100)
	for i := range big {
		big[i] = rankHit(int64(i+1), 1, "one.example", strings.Repeat("a", 8192))
	}
	for i := 0; i < 10; i++ {
		c.put(cacheKey{210 + byte(i)}, [][]Hit{big}, now, now)
	}
	if c.bytes > candidateCacheBytes || len(c.entries) > candidateCacheEntries {
		t.Fatal(c.bytes, len(c.entries))
	}
	c.put(cacheKey{250}, [][]Hit{big, big, big}, now, now)
	if _, ok := c.get(cacheKey{250}, now); ok {
		t.Fatal("oversized batch admitted")
	}
	c.put(cacheKey{251}, [][]Hit{nil}, now, now)
	if _, ok := c.get(cacheKey{251}, now); ok {
		t.Fatal("empty batch cached")
	}
}

func TestCandidateCacheKeyIsolation(t *testing.T) {
	seen := map[cacheKey]string{}
	for _, q := range []string{"ремонт квартиры", `"ремонт квартиры"`, "ремонт OR квартиры", "ремонт квартиры -цена", "ремонт квартиры site:example.org", "квартиры ремонт"} {
		p, err := Parse(q)
		if err != nil {
			t.Fatal(err)
		}
		key := candidateKey(p)
		if prev, ok := seen[key]; ok {
			t.Fatal(prev, q)
		}
		seen[key] = q
	}
}

func TestCachedSearchRevalidatesPolicy(t *testing.T) {
	h := rankHit(1, 1, "one.example", "test1")
	r := rankRegistry(t, h)
	calls := 0
	e, _ := New(backendFunc(func(context.Context, []Term, []Term, string, int) ([]Hit, error) { calls++; return []Hit{h}, nil }), r, 1)
	for i := 0; i < 2; i++ {
		p, err := e.SearchPage(context.Background(), "test1", 1)
		if err != nil || len(p.Hits) != 1 || p.Hits[0] != h {
			t.Fatal(p, err)
		}
	}
	if calls != 1 {
		t.Fatal(calls)
	}
	if err := r.Apply(publication.Event{Version: 2, DocumentID: 1}); err != nil {
		t.Fatal(err)
	}
	p, err := e.SearchPage(context.Background(), "test1", 1)
	if err != nil || len(p.Hits) != 0 || calls != 1 {
		t.Fatal(p, err, calls)
	}
	// Even a cached query fails closed on a publication sequence gap.
	if err = r.Apply(publication.Event{Version: 4, DocumentID: 1}); err == nil {
		t.Fatal("expected gap")
	}
	if _, err = e.SearchPage(context.Background(), "test1", 1); !errors.Is(err, ErrUnavailable) || calls != 1 {
		t.Fatal(err, calls)
	}
}

func TestCacheScopeAndFailures(t *testing.T) {
	h := rankHit(1, 1, "one.example", "test")
	calls := 0
	fail := true
	e, _ := New(backendFunc(func(_ context.Context, terms, _ []Term, _ string, _ int) ([]Hit, error) {
		calls++
		if fail && terms[0].Text == "other" {
			return nil, ErrUnavailable
		}
		return []Hit{h}, nil
	}), rankRegistry(t, h), 1)
	if _, err := e.SearchPage(context.Background(), "test OR other", 1); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	fail = false
	if _, err := e.SearchPage(context.Background(), "test OR other", 1); err != nil || calls != 4 {
		t.Fatal(err, calls)
	}
	if _, err := e.SearchPage(context.Background(), "test OR other", 1); err != nil || calls != 4 {
		t.Fatal(err, calls)
	}
	if _, err := e.Search(context.Background(), "test OR other"); err != nil || calls != 6 {
		t.Fatal(err, calls)
	}
	if _, err := e.SearchOrigin(context.Background(), "test OR other", "https://one.example"); err != nil || calls != 8 {
		t.Fatal(err, calls)
	}
}

func TestExpiredCacheDoesNotMaskIndexFailure(t *testing.T) {
	h := rankHit(1, 1, "one.example", "test1")
	calls := 0
	fail := false
	e, _ := New(backendFunc(func(context.Context, []Term, []Term, string, int) ([]Hit, error) {
		calls++
		if fail {
			return nil, ErrUnavailable
		}
		return []Hit{h}, nil
	}), rankRegistry(t, h), 1)
	if p, err := e.SearchPage(context.Background(), "test1", 1); err != nil || len(p.Hits) != 1 {
		t.Fatal(p, err)
	}
	fail = true
	if p, err := e.SearchPage(context.Background(), "test1", 1); err != nil || len(p.Hits) != 1 || calls != 1 {
		t.Fatal(p, err, calls)
	}
	plan, _ := Parse("test1")
	// Expire the stored observation directly; no sleep or wall-clock race.
	e.cache.mu.Lock()
	e.cache.entries[candidateKey(plan)].Value.(*candidateEntry).started = time.Now().Add(-candidateCacheTTL)
	e.cache.mu.Unlock()
	if _, err := e.SearchPage(context.Background(), "test1", 1); !errors.Is(err, ErrUnavailable) || calls != 2 {
		t.Fatal(err, calls)
	}
}

func TestCandidateCacheConcurrent(t *testing.T) {
	c := newCandidateCache()
	now := time.Now()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				key := cacheKey{byte((i + j) % 40)}
				c.put(key, [][]Hit{{rankHit(1, 1, "one.example", fmt.Sprint(i))}}, now, now)
				if got, ok := c.get(key, now); ok && len(got[0]) != 1 {
					t.Error("corrupt cache")
				}
			}
		}(i)
	}
	wg.Wait()
	if c.bytes > candidateCacheBytes || len(c.entries) > candidateCacheEntries {
		t.Fatal(c.bytes, len(c.entries))
	}
}
