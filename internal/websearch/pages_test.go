package websearch

import (
	"context"
	"net/http/httptest"
	"strings"
	"strconv"
	"testing"

	"github.com/venomimonstro/Olya_poisk_new/internal/search"
)

type pagedStub func(context.Context, string, int) (search.PageResult, error)

func (s pagedStub) Search(context.Context, string) ([]search.Hit, error) {
	panic("legacy search called")
}
func (s pagedStub) SearchPage(c context.Context, q string, p int) (search.PageResult, error) {
	return s(c, q, p)
}
func TestPageNavigation(t *testing.T) {
	for _, tc := range []struct {
		path           string
		number, status int
		next, prev     bool
	}{
		{"/search?q=ремонт", 1, 200, true, false},
		{"/search?q=ремонт&page=2", 2, 200, true, true},
		{"/search?q=ремонт&page=5", 5, 200, false, true},
		{"/search?q=ремонт&page=4", 4, 200, false, true},
		{"/search?q=ремонт&page=0", 0, 400, false, false},
		{"/search?q=ремонт&page=6", 6, 200, true, true},
		{"/search?q=ремонт&page=9", 9, 200, true, true},
		{"/search?q=ремонт&page=10", 10, 200, false, true},
		{"/search?q=ремонт&page=11", 0, 400, false, false},
		{"/search?q=ремонт&page=01", 0, 400, false, false},
		{"/search?q=ремонт&page=2&page=3", 0, 400, false, false},
		{"/search?q=ремонт&page=2&extra=1", 0, 400, false, false},
	} {
		t.Run(tc.path, func(t *testing.T) {
			calls := 0
			h, _ := New(pagedStub(func(_ context.Context, q string, p int) (search.PageResult, error) {
				calls++
				if q != "ремонт" || p != tc.number {
					t.Fatal(q, p)
				}
				var hits []search.Hit
				if p != 4 {
					for i := 0; i < 10; i++ {
						hits = append(hits, search.Hit{Title: "ремонт", URL: "https://example.org/"})
					}
				}
				return search.PageResult{SearchResult: search.SearchResult{Hits: hits}, HasNext: tc.next}, nil
			}))
			w := httptest.NewRecorder()
			h.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
			body := w.Body.String()
			if w.Code != tc.status || strings.Contains(body, `rel="next"`) != tc.next || strings.Contains(body, `rel="prev"`) != tc.prev {
				t.Fatal(w.Code, body)
			}
			if tc.number == 0 && calls != 0 || tc.number > 0 && calls != 1 {
				t.Fatal(calls)
			}
			if tc.next && !strings.Contains(body, "page="+strconv.Itoa(tc.number+1)+"&amp;q=%D1%80%D0%B5%D0%BC%D0%BE%D0%BD%D1%82") {
				t.Fatal("wrong next link", body)
			}
			if tc.number == 4 && !strings.Contains(body, "На этой странице больше нет") {
				t.Fatal(body)
			}
		})
	}
}
func TestRejectInvalidPageContract(t *testing.T) {
	h, _ := New(pagedStub(func(context.Context, string, int) (search.PageResult, error) {
		return search.PageResult{HasNext: true}, nil
	}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/search?q=test", nil))
	if w.Code != 503 || strings.Contains(w.Body.String(), `rel="next"`) {
		t.Fatal(w.Code, w.Body.String())
	}
}
