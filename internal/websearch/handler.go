// Package websearch renders the anonymous search interface. It does not
// start a listener; deployment must supply an initialized search engine.
package websearch

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"unicode/utf8"

	"github.com/venomimonstro/Olya_poisk_new/internal/search"
)

type Searcher interface {
	Search(context.Context, string) ([]search.Hit, error)
}
type DetailedSearcher interface {
	SearchDetailed(context.Context, string) (search.SearchResult, error)
}
type PagedSearcher interface {
	SearchPage(context.Context, string, int) (search.PageResult, error)
}
type Handler struct{ engine Searcher; directory bool; maps bool; observer func(context.Context,string) }
func(h *Handler) EnableMaps(){h.maps=true}
// SetObserver is configured once before the HTTP listener starts.
func(h *Handler) SetObserver(f func(context.Context,string)){h.observer=f}

func New(engine Searcher) (*Handler, error) { return NewWithDirectory(engine,false) }
func NewWithDirectory(engine Searcher, directory bool) (*Handler, error) {
	if engine == nil {
		return nil, errors.New("missing search engine")
	}
	return &Handler{engine:engine,directory:directory}, nil
}

type page struct {
	Query, Message, Suggestion string
	Results                    []resultView
	Searched                   bool
 Directory                  bool
 Wordstat                   bool
 Maps                       bool
	Number                     int
	Previous, Next             string
}

//go:embed search.html
var pageHTML string

//go:embed search.css
var css string

var layout = template.Must(template.New("search").Parse(pageHTML))

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
	w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "Method not allowed", 405)
		return
	}
	if len(r.URL.RawQuery) > 4096 {
		http.Error(w, "Query too long", 400)
		return
	}
	switch r.URL.Path {
	case "/assets/search.css":
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		w.Write([]byte(css))
		return
	case "/":
		h.render(w, 200, page{})
		return
	case "/search":
	default:
		http.NotFound(w, r)
		return
	}
	values, err := url.ParseQuery(r.URL.RawQuery)
	number, valid := searchPageNumber(values)
	if err != nil || !valid {
		h.render(w, 400, page{Searched: true, Message: "Введите корректный запрос."})
		return
	}
	q := values.Get("q")
	p := page{Searched: true, Number: number}
	if len(q) <= 1024 && utf8.ValidString(q) && utf8.RuneCountInString(q) <= 256 {
		p.Query = q
	}
	plan, err := search.Parse(q)
	if err != nil {
		p.Message = "Запрос не поддерживается. Проверьте поисковые операторы."
		h.render(w, 400, p)
		return
	}
	var hits []search.Hit
	hasNext := false
	if paged, ok := h.engine.(PagedSearcher); ok {
		var result search.PageResult
		result, err = paged.SearchPage(r.Context(), q, number)
		hits = result.Hits
		hasNext = result.HasNext
		if err == nil && number == 1 && len(hits) == 0 {
			if _, e := search.Parse(result.Suggestion); e == nil && result.Suggestion != q {
				p.Suggestion = result.Suggestion
			}
		}
	} else if number != 1 {
		h.render(w, 400, page{Searched: true, Query: q, Message: "Эта страница недоступна."})
		return
	} else if detailed, ok := h.engine.(DetailedSearcher); ok {
		var result search.SearchResult
		result, err = detailed.SearchDetailed(r.Context(), q)
		hits = result.Hits
		if err == nil && len(hits) == 0 {
			if _, e := search.Parse(result.Suggestion); e == nil && result.Suggestion != q {
				p.Suggestion = result.Suggestion
			}
		}
	} else {
		hits, err = h.engine.Search(r.Context(), q)
	}
	switch {
	case errors.Is(err, search.ErrBusy):
		w.Header().Set("Retry-After", "2")
		p.Message = "Поиск перегружен. Попробуйте ещё раз."
		h.render(w, 429, p)
	case errors.Is(err, search.ErrQuery):
		p.Message = "Запрос не поддерживается."
		h.render(w, 400, p)
	case err != nil || len(hits) > search.PageSize || hasNext && (len(hits) != search.PageSize || number == search.MaxPages):
		w.Header().Set("Retry-After", "5")
		p.Message = "Поиск временно недоступен."
		h.render(w, 503, p)
	default:
		p.Results = makeResults(hits, plan)
        if number==1&&h.observer!=nil{h.observer(r.Context(),q)}
		if number > 1 {
			p.Previous = pageURL(q, number-1)
		}
		if hasNext {
			p.Next = pageURL(q, number+1)
		}
		if len(hits) == 0 && number > 1 {
			p.Message = "На этой странице больше нет доступных документов. Вернитесь к предыдущей странице или повторите поиск."
		} else if len(hits) == 0 {
			p.Message = "В текущем индексе не найдено подходящих документов. Попробуйте сократить запрос или убрать ограничивающие операторы."
		}
		h.render(w, 200, p)
	}
}
func (h *Handler) render(w http.ResponseWriter, status int, p page) {
	p.Directory=h.directory;p.Wordstat=h.observer!=nil;p.Maps=h.maps
	var b bytes.Buffer
	if err := layout.Execute(&b, p); err != nil {
		http.Error(w, "Page unavailable", 500)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	w.Write(b.Bytes())
}

// Only canonical decimal pages and one query are accepted. Unknown keys,
// repeated values and oversized offsets fail before any engine request.
func searchPageNumber(values url.Values) (int, bool) {
	if len(values["q"]) != 1 || len(values) > 2 {
		return 0, false
	}
	for key := range values {
		if key != "q" && key != "page" {
			return 0, false
		}
	}
	v, ok := values["page"]
	if !ok {
		return 1, true
	}
	if len(v) != 1 {
		return 0, false
	}
	n, err := strconv.Atoi(v[0])
	if err != nil || n < 1 || n > search.MaxPages || strconv.Itoa(n) != v[0] {
		return 0, false
	}
	return n, true
}
func pageURL(q string, n int) string {
	values := url.Values{"q": {q}}
	if n > 1 {
		values.Set("page", strconv.Itoa(n))
	}
	return "/search?" + values.Encode()
}
