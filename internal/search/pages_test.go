package search

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/venomimonstro/Olya_poisk_new/internal/publication"
)

func TestSearchPages(t *testing.T) {
	var rows []Hit
	for i := 1; i <= 100; i++ {
		rows = append(rows, rankHit(int64(i), int64(i), fmt.Sprintf("site%d.example", i), "ремонт"))
	}
	registry := rankRegistry(t, rows...)
	calls := 0
	backend := backendFunc(func(_ context.Context, _ []Term, _ []Term, _ string, limit int) ([]Hit, error) {
		calls++
		if limit != 100 {
			t.Fatal("retrieval budget changed", limit)
		}
		return rows, nil
	})
	e, _ := New(backend, registry, 1)
	legacy, err := e.Search(context.Background(), "ремонт")
	if err != nil || len(legacy) != PageSize {
		t.Fatal(legacy, err)
	}
	seen := map[int64]bool{}
	for n := 1; n <= MaxPages; n++ {
		got, err := e.SearchPage(context.Background(), "ремонт", n)
		if err != nil || len(got.Hits) != PageSize || got.HasNext != (n < MaxPages) || got.Suggestion != "" {
			t.Fatal(n, got, err)
		}
		if n == 1 && !reflect.DeepEqual(got.Hits, legacy) {
			t.Fatal("first page changed")
		}
		for _, h := range got.Hits {
			if seen[h.DocumentID] {
				t.Fatal("duplicate across pages", h)
			}
			seen[h.DocumentID] = true
		}
	}
	for _, n := range []int{-1, 0, MaxPages + 1} {
		if _, err := e.SearchPage(context.Background(), "ремонт", n); !errors.Is(err, ErrQuery) {
			t.Fatal(err)
		}
	}
	if calls != 2 {
		t.Fatal("unexpected retrieval count", calls)
	}
}

func TestSearchPageRechecksVisibility(t *testing.T) {
	var rows []Hit
	for i := 1; i <= 12; i++ {
		rows = append(rows, rankHit(int64(i), 1, "same.example", "ремонт"))
	}
	registry := rankRegistry(t, rows...)
	e, _ := New(backendFunc(func(context.Context, []Term, []Term, string, int) ([]Hit, error) { return rows, nil }), registry, 1)
	got, err := e.SearchPage(context.Background(), "ремонт", 2)
	if err != nil || len(got.Hits) != 2 || got.HasNext {
		t.Fatal(got, err)
	}
	if err = registry.Apply(publication.Event{Version: 2, DocumentID: 12}); err != nil {
		t.Fatal(err)
	}
	got, err = e.SearchPage(context.Background(), "ремонт", 2)
	if err != nil || len(got.Hits) != 1 || got.Hits[0].DocumentID != 11 || got.HasNext {
		t.Fatal(got, err)
	}
}

func TestPageCorrectionStableAcrossPages(t *testing.T) {
	h := rankHit(1, 1, "good.example", "привет")
	calls := 0
	e, _ := New(backendFunc(func(_ context.Context, terms []Term, _ []Term, _ string, _ int) ([]Hit, error) {
		calls++
		if terms[0].Text == "привет" {
			return []Hit{h}, nil
		}
		return nil, nil
	}), rankRegistry(t, h), 1)
	got, err := e.SearchPage(context.Background(), "ghbdtn", 2)
	if err != nil || got.Suggestion != "привет" || len(got.Hits) != 0 || calls != 2 {
		t.Fatal(got, err, calls)
	}
	got, err = e.SearchPage(context.Background(), "ghbdtn", 1)
	if err != nil || got.Suggestion != "привет" || len(got.Hits) != 1 || calls != 4 {
		t.Fatal(got, err, calls)
	}
}
