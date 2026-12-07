package search

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/venomimonstro/Olya_poisk_new/internal/publication"
	"github.com/venomimonstro/Olya_poisk_new/internal/rankprofile"
)

func TestSiteRankPublicOnlyAndVersionFence(t *testing.T) {
	a := rankHit(1, 1, "weak.example", "ремонт")
	b := rankHit(2, 2, "good.example", "ремонт")
	r := rankRegistry(t, a, b)
	p, err := rankprofile.New(rankprofile.Document{
		Schema: rankprofile.Schema, Algorithm: rankprofile.Algorithm,
		EvidenceSHA256: strings.Repeat("a", 64), Version: 1, ObservedAt: time.Now(),
		Scores: []rankprofile.Score{{Host: a.Host, Authority: 0, Confidence: 1}, {Host: b.Host, Authority: 1, Confidence: 1}},
	})
	if err != nil {
		t.Fatal(err)
	}
	e, err := NewWithProfile(backendFunc(func(context.Context, []Term, []Term, string, int) ([]Hit, error) { return []Hit{a, b}, nil }), r, 1, p)
	if err != nil {
		t.Fatal(err)
	}
	got, err := e.SearchPage(context.Background(), "ремонт", 1)
	if err != nil || len(got.Hits) != 2 || got.Hits[0] != b {
		t.Fatal(got, err)
	}
	exact, err := e.Search(context.Background(), "ремонт")
	if err != nil || len(exact) != 2 || exact[0] != a {
		t.Fatal(exact, err)
	}
	if err = r.Apply(publication.Event{Version: 2, DocumentID: a.DocumentID, RevisionID: a.RevisionID}); err != nil {
		t.Fatal(err)
	}
	got, err = e.SearchPage(context.Background(), "ремонт", 1)
	if err != nil || len(got.Hits) != 2 || got.Hits[0] != a {
		t.Fatal(got, err)
	}
	if err = r.Apply(publication.Event{Version: 3, DocumentID: b.DocumentID}); err != nil {
		t.Fatal(err)
	}
	got, err = e.SearchPage(context.Background(), "ремонт", 1)
	if err != nil || len(got.Hits) != 1 || got.Hits[0] != a {
		t.Fatal(got, err)
	}
}
