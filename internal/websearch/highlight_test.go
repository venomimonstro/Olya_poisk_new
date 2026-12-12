package websearch

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/venomimonstro/Olya_poisk_new/internal/search"
)

func TestHighlightWholeWords(t *testing.T) {
	p, e := search.Parse(`ремонт OR "квартиры в Москве" -бесплатно site:example.org`)
	if e != nil {
		t.Fatal(e)
	}
	text := "РЕМОНТ, ремонтом; квартиры в Москве бесплатно example.org"
	parts := highlight(text, positiveWords(p))
	var all, marked strings.Builder
	for _, part := range parts {
		all.WriteString(part.Text)
		if part.Match {
			marked.WriteString(part.Text + "|")
		}
	}
	if all.String() != text || marked.String() != "РЕМОНТ|квартиры|в|Москве|" {
		t.Fatal(parts)
	}
}

func TestHighlightBounds(t *testing.T) {
	text := strings.Repeat("ремонт ", 100)
	parts := highlight(text, map[string]bool{"ремонт": true})
	var all strings.Builder
	n := 0
	for _, part := range parts {
		all.WriteString(part.Text)
		if part.Match {
			n++
		}
	}
	if n != 32 || all.String() != text {
		t.Fatal(n, all.Len())
	}
}

func TestHighlightedResults(t *testing.T) {
	h, _ := New(stub(func(context.Context, string) ([]search.Hit, error) {
		return []search.Hit{
			{URL: "https://example.org/a", Title: "<script>ремонт</script>", Host: "example.org", Snippet: "<img src=x> РЕМОНТ бесплатно"},
			{URL: "https://other.example/", Host: "other.example"},
		}, nil
	}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/search?q=ремонт+-бесплатно", nil))
	body := w.Body.String()
	for _, want := range []string{"&lt;script&gt;<mark>ремонт</mark>&lt;/script&gt;", "&lt;img src=x&gt; <mark>РЕМОНТ</mark> бесплатно", "Результатов на странице: 2", ">other.example</a>", "Как искать"} {
		if !strings.Contains(body, want) {
			t.Fatal(want, body)
		}
	}
	if w.Code != 200 || strings.Contains(body, "<script>") || strings.Contains(body, "<img") || strings.Contains(body, "<mark>бесплатно</mark>") || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(w.Code, body)
	}
}

func TestInvalidQueryRetainedSafely(t *testing.T) {
	h, _ := New(stub(func(context.Context, string) ([]search.Hit, error) {
		t.Fatal("invalid query reached search")
		return nil, nil
	}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/search?q=OR", nil))
	if w.Code != 400 || !strings.Contains(w.Body.String(), `value="OR"`) {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestEmbeddedStylesheet(t *testing.T) {
	h, _ := New(stub(func(context.Context, string) ([]search.Hit, error) { t.Fatal("asset reached search"); return nil, nil }))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/assets/search.css", nil))
	if w.Code != 200 || w.Header().Get("Content-Type") != "text/css; charset=utf-8" || !strings.Contains(w.Body.String(), "mark {") || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal(w.Code, w.Header())
	}
}
