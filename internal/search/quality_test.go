package search

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/venomimonstro/Olya_poisk_new/internal/publication"
)

func TestRankingIgnoresUnpublishedAndDuplicateRows(t *testing.T) {
	a := rankHit(1, 1, "one.example", "test")
	b := rankHit(2, 2, "two.example", "test")
	c := rankHit(3, 3, "three.example", "test")
	registry := rankRegistry(t, a, b, c)
	search := func(noisy bool) []Hit {
		backend := backendFunc(func(_ context.Context, terms, _ []Term, _ string, _ int) ([]Hit, error) {
			if terms[0].Text == "test" {
				return []Hit{a, b, c}, nil
			}
			if !noisy {
				return []Hit{b, a, c}, nil
			}
			rows := []Hit{b, b}
			for i := int64(10); i < 90; i++ {
				rows = append(rows, rankHit(i, i, "hidden.example", "test"))
			}
			stale := a
			stale.RevisionID--
			return append(rows, stale, a, c), nil
		})
		e, err := New(backend, registry, 1)
		if err != nil {
			t.Fatal(err)
		}
		hits, err := e.Search(context.Background(), "test OR other")
		if err != nil {
			t.Fatal(err)
		}
		return hits
	}
	clean, noisy := search(false), search(true)
	if !reflect.DeepEqual(clean, noisy) || len(noisy) != 3 {
		t.Fatal(clean, noisy)
	}
}

func TestConflictingDuplicateWithinBranch(t *testing.T) {
	a := rankHit(1, 1, "one.example", "test")
	b := a
	b.Title = "conflict"
	backend := backendFunc(func(context.Context, []Term, []Term, string, int) ([]Hit, error) { return []Hit{a, b}, nil })
	e, err := New(backend, rankRegistry(t, a), 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.Search(context.Background(), "test"); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
}

func TestRevocationDuringRanking(t *testing.T) {
	a := rankHit(1, 1, "one.example", "test")
	b := rankHit(2, 2, "two.example", "test")
	registry := rankRegistry(t, a, b)
	calls := 0
	policy := policyFunc(func(refs []Revision) ([]bool, error) {
		calls++
		if calls == 2 {
			if e := registry.Apply(publication.Event{Version: 2, DocumentID: a.DocumentID}); e != nil {
				t.Fatal(e)
			}
		}
		return registry.Check(refs)
	})
	backend := backendFunc(func(context.Context, []Term, []Term, string, int) ([]Hit, error) { return []Hit{a, b}, nil })
	e, err := New(backend, policy, 1)
	if err != nil {
		t.Fatal(err)
	}
	hits, err := e.Search(context.Background(), "test")
	if err != nil || calls != 2 || !reflect.DeepEqual(hits, []Hit{b}) {
		t.Fatal(hits, err, calls)
	}
}

// Synthetic judgments are deliberately explicit. These fixtures catch
// regressions; they are not a representative sample of real search traffic.
func ndcgAt(hits []Hit, grades map[int64]int, k int) float64 {
	dcg := 0.0
	for i, h := range hits {
		if i >= k {
			break
		}
		dcg += float64((int(1)<<grades[h.DocumentID])-1) / math.Log2(float64(i+2))
	}
	ideal := 0.0
	rank := 0
	for grade := 3; grade > 0; grade-- {
		for _, g := range grades {
			if g == grade && rank < k {
				ideal += float64((int(1)<<grade)-1) / math.Log2(float64(rank+2))
				rank++
			}
		}
	}
	if ideal == 0 {
		return 0
	}
	return dcg / ideal
}

func TestJudgedRankingFixtures(t *testing.T) {
	for _, tc := range []struct{ query, exact, partial, spam string }{
		{"ремонт квартиры", "Ремонт квартиры", "Квартиры под ремонт", "ремонт ремонт ремонт ремонт ремонт ремонт квартиры квартиры"},
		{"купить ноутбук", "Купить ноутбук", "Ноутбук можно купить", "купить купить купить купить купить купить ноутбук ноутбук"},
		{"\"доставка цветов\"", "Доставка цветов", "Цветов доставка", "доставка доставка доставка доставка доставка доставка цветов цветов"},
		{"BMW X5", "BMW X5 — каталог", "X5 для BMW", "bmw bmw bmw bmw bmw bmw x5 x5"},
	} {
		t.Run(tc.query, func(t *testing.T) {
			bad := rankHit(1, 1, "spam.example", tc.spam)
			middle := rankHit(2, 2, "partial.example", tc.partial)
			good := rankHit(3, 3, "exact.example", tc.exact)
			baseline := []Hit{bad, middle, good}
			grades := map[int64]int{1: 0, 2: 1, 3: 3}
			backend := backendFunc(func(context.Context, []Term, []Term, string, int) ([]Hit, error) { return baseline, nil })
			e, err := New(backend, rankRegistry(t, bad, middle, good), 1)
			if err != nil {
				t.Fatal(err)
			}
			hits, err := e.Search(context.Background(), tc.query)
			if err != nil || len(hits) != 3 || hits[0] != good {
				t.Fatal(hits, err)
			}
			before, after := ndcgAt(baseline, grades, 3), ndcgAt(hits, grades, 3)
			t.Logf("fixture NDCG@3 baseline=%.4f reranked=%.4f", before, after)
			if after < .999 || after <= before {
				t.Fatal(before, after)
			}
		})
	}
}

func BenchmarkRanking300Candidates(b *testing.B) {
	rows := make([]Hit, 300)
	entries := make(map[int64]int64, len(rows))
	for i := range rows {
		id := int64(i + 1)
		rows[i] = rankHit(id, id, fmt.Sprintf("site%d.example", i), "Ремонт квартиры — каталог услуг и стоимость")
		rows[i].Snippet = "Ремонт квартиры, цены и отзывы"
		entries[id] = rows[i].RevisionID
	}
	r, err := publication.New(len(rows))
	if err != nil {
		b.Fatal(err)
	}
	if err = r.Replace(1, entries, time.Now()); err != nil {
		b.Fatal(err)
	}
	backend := backendFunc(func(_ context.Context, terms, _ []Term, _ string, _ int) ([]Hit, error) {
		switch terms[0].Text {
		case "ремонт":
			return rows[:100], nil
		case "услуги":
			return rows[100:200], nil
		default:
			return rows[200:], nil
		}
	})
	e, err := New(backend, r, 1)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		hits, err := e.Search(context.Background(), "ремонт квартиры OR услуги ремонта OR стоимость ремонта")
		if err != nil || len(hits) != 10 {
			b.Fatal(len(hits), err)
		}
	}
}
