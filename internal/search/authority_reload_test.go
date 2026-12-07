package search

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/venomimonstro/Olya_poisk_new/internal/publication"
	"github.com/venomimonstro/Olya_poisk_new/internal/rankprofile"
)

func TestRankReloadWithCachedCandidates(t *testing.T) {
	a := rankHit(1, 1, "weak.example", "ремонт")
	b := rankHit(2, 2, "good.example", "ремонт")
	r := rankRegistry(t, a, b)
	store := rankprofile.NewStore(nil)
	calls := 0
	e, err := NewWithProfileStore(backendFunc(func(context.Context, []Term, []Term, string, int) ([]Hit, error) {
		calls++
		return []Hit{a, b}, nil
	}), r, 1, store)
	if err != nil {
		t.Fatal(err)
	}
	load := func(version int64, at time.Time) func() (*rankprofile.Profile, error) {
		return func() (*rankprofile.Profile, error) {
			return rankprofile.New(rankprofile.Document{
				Schema: rankprofile.Schema, Algorithm: rankprofile.Algorithm,
				EvidenceSHA256: strings.Repeat("a", 64), Version: version, ObservedAt: at,
				Scores: []rankprofile.Score{{Host: a.Host, Authority: 0, Confidence: 1}, {Host: b.Host, Authority: 1, Confidence: 1}},
			})
		}
	}
	check := func(want Hit, count int) {
		t.Helper()
		got, err := e.SearchPage(context.Background(), "ремонт", 1)
		if err != nil || len(got.Hits) != count || got.Hits[0] != want || calls != 1 {
			t.Fatal(got, err, calls)
		}
	}
	check(a, 2)
	if err := store.Refresh(load(1, time.Now())); err != nil {
		t.Fatal(err)
	}
	check(b, 2)
	if err := store.Refresh(func() (*rankprofile.Profile, error) { return nil, errors.New("bad profile") }); err == nil {
		t.Fatal("load failure ignored")
	}
	check(a, 2)
	if err := store.Refresh(load(1, time.Now().Add(-rankprofile.Lifetime))); err != nil {
		t.Fatal(err)
	}
	check(a, 2)
	if err := store.Refresh(load(1, time.Now())); err != nil {
		t.Fatal(err)
	}
	check(b, 2)
	if err := r.Apply(publication.Event{Version: 2, DocumentID: b.DocumentID}); err != nil {
		t.Fatal(err)
	}
	if err := store.Refresh(load(2, time.Now())); err != nil {
		t.Fatal(err)
	}
	check(a, 1)
}
