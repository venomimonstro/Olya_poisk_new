// Package websearch renders the anonymous search interface. It does not
// start a listener; deployment must supply an initialized search engine.
package websearch

import (
	"bytes"
	"context"
	"time"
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
type Handler struct{ engine Searcher; directory bool; maps bool; observer func(context.Context,string); options Options; slots chan struct{}; stats *Stats; statsHash [32]byte; statsEnabled bool; indexCoverage *IndexCoverage; products search.ProductSource; feedback *search.Feedback; projectCounter *ProjectCounter }
func(h *Handler) SetFeedback(f *search.Feedback){h.feedback=f}
func(h *Handler) EnableMaps(){h.maps=true}
// SetObserver is configured once before the HTTP listener starts.
func(h *Handler) SetObserver(f func(context.Context,string)){h.observer=f}

func New(engine Searcher) (*Handler, error) { return NewWithDirectory(engine,false) }
func NewWithDirectory(engine Searcher, directory bool) (*Handler, error) {
	if engine == nil {
		return nil, errors.New("missing search engine")
	}
	h:=&Handler{engine:engine,directory:directory};if e:=h.Configure(Options{Parallel:16});e!=nil{return nil,e};return h,nil
}

type page struct {
	Query, Message, Suggestion, SearchTime string
 Portal, AI, Info, ChatURL string
 Coverage *CoverageSnapshot
 Counter *counterConfig
 Region string
 Regions []string
 SuggestionURL string
 CSSVersion string
 ProductsEnabled,ProductsMode bool
 ProductsURL,WebURL,MapsURL string
 ProductCards []productView
 Beta bool
	Results                    []resultView
	Searched                   bool
 Directory                  bool
 Wordstat                   bool
 Maps                       bool
	Number                     int
	Previous, Next             string
 Pages []pageLink
}

//go:embed search.html
var pageHTML string

//go:embed search.css
var css string

var layout = template.Must(template.New("search").Funcs(template.FuncMap{"displayPath": displayPath, "siteInitial": siteInitial, "countFmt": formatCoverageCount}).Parse(pageHTML))

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
 if r.URL.Path=="/search"&&r.Method=="GET"{
  start:=time.Now();t:=&trackedWriter{ResponseWriter:w};defer func(){h.stats.Record(t.code,t.empty,time.Since(start))}()
  select{case h.slots<-struct{}{}:defer func(){<-h.slots}();default:t.Header().Set("Cache-Control","no-store");t.Header().Set("Retry-After","2");t.Header().Set("X-Content-Type-Options","nosniff");http.Error(t,"Поиск перегружен. Попробуйте ещё раз.",429);return}
  h.handle(t,r);return
 }
 h.handle(w,r)
}
func (h *Handler) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	csp := "default-src 'none'; style-src 'self'; img-src https:; form-action 'self'"
	if h.options.AIOrigin != "" { csp += " " + h.options.AIOrigin }
 if h.options.ChatOrigin!=""{csp+=" "+h.options.ChatOrigin}
	if h.feedback!=nil{csp+="; connect-src 'self'"}
 w.Header().Set("Content-Security-Policy", csp + "; base-uri 'none'; frame-ancestors 'none'")
	w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method==http.MethodPost&&r.URL.Path=="/search"&&h.feedback!=nil{h.recordFeedback(w,r);return}
 if r.Method != http.MethodGet && !(r.Method==http.MethodHead&&(r.URL.Path=="/assets/search.css"||r.URL.Path=="/favicon.svg")) {
		w.Header().Set("Allow", "GET")
		http.Error(w, "Method not allowed", 405)
		return
	}
	if len(r.URL.RawQuery) > 4096 {
		http.Error(w, "Query too long", 400)
		return
	}
	switch r.URL.Path {
    case "/favicon.svg":
        serveFavicon(w,r);return
	case "/assets/project-analytics.js":
        serveProjectAnalytics(w,r);return
	case "/assets/search.css":
        if r.URL.ForceQuery||(r.URL.RawQuery!=""&&r.URL.RawQuery!="v="+cssVersion){http.Error(w,"Bad request",400);return}
        serveCSS(w,r)
		return
	case "/help","/about","/privacy","/account":
        if r.URL.RawQuery!=""||r.URL.ForceQuery{http.Error(w,"Bad request",400);return};h.render(w,200,page{Info:r.URL.Path});return
	case "/":
        if r.URL.RawQuery!=""||r.URL.ForceQuery{http.Error(w,"Bad request",400);return}
		p:=page{}
        if !h.options.Beta&&r.Host=="aionet.ru"{p.Counter=h.projectCounter.get()}
        if p.Counter!=nil{
         // Exact provider origin, no unsafe-inline or eval. Keep feedback
         // same-origin if enabled. No scripts on SERP or sensitive routes.
         policy:="default-src 'none'; style-src 'self'; img-src https:; script-src 'self' https://mc.yandex.ru; connect-src 'self' https://mc.yandex.ru; form-action 'self'"
         if h.options.AIOrigin!=""{policy+=" "+h.options.AIOrigin};if h.options.ChatOrigin!=""{policy+=" "+h.options.ChatOrigin}
         w.Header().Set("Content-Security-Policy",policy+"; base-uri 'none'; frame-ancestors 'none'")
        }
		h.render(w, 200, p)
		return
	case "/ai","/ai/":
        if h.options.ChatOrigin==""{http.NotFound(w,r);return}
        // Fixed destination; carry only a single bounded search draft.
        v,e:=url.ParseQuery(r.URL.RawQuery);if e!=nil||len(v["q"])>1||len(v.Get("q"))>1024||!utf8.ValidString(v.Get("q")){http.Error(w,"Bad request",400);return}
        target:=h.options.ChatOrigin+"/ai";if q:=v.Get("q");q!=""{target+="?"+url.Values{"q":{q}}.Encode()};http.Redirect(w,r,target,http.StatusSeeOther);return
	case "/ask":
		if h.options.AIOrigin == "" { http.NotFound(w,r); return }
		raw:=r.URL.RawQuery
  if values,e:=url.ParseQuery(raw);e==nil{if region,exists:=values["region"];exists&&len(region)==1&&search.ValidRegion(region[0]){values.Del("region");raw=values.Encode()}}
  q, ok := draftQuery(raw)
		if !ok { http.Error(w,"Bad request",400); return }
		if _, e := search.Parse(q); e != nil { http.Error(w,"Bad request",400); return }
		http.Redirect(w,r,h.options.AIOrigin+"/workspace/ai?"+url.Values{"q":{q}}.Encode(),http.StatusSeeOther)
		return
	case "/search":
	default:
		http.NotFound(w, r)
		return
	}
	values, err := url.ParseQuery(r.URL.RawQuery)
 if err==nil&&len(values)==1&&len(values["type"])==1&&values.Get("type")=="products"&&h.products!=nil{h.render(w,200,page{Searched:true,ProductsMode:true,Number:1,Message:"Введите название товара, модель или марку."});return}
	number, valid := searchPageNumber(values)
	if err != nil || !valid {
		h.render(w, 400, page{Searched: true, Message: "Введите корректный запрос."})
		return
	}
	q := values.Get("q")
	p := page{Searched: true, Number: number,Region:values.Get("region"),ProductsMode:values.Get("type")=="products"}
 if p.ProductsMode&&h.products==nil{h.render(w,503,p);return}
	if len(q) <= 1024 && utf8.ValidString(q) && utf8.RuneCountInString(q) <= 256 {
		p.Query = q
	}
	plan, err := search.ParseWeb(q)
	if err != nil {
		p.Message = "Запрос не поддерживается. Проверьте поисковые операторы."
		h.render(w, 400, p)
		return
	}
	started := time.Now()
 if p.ProductsMode{h.serveProducts(w,r,p,started);return}
	var hits []search.Hit
	hasNext := false
 availablePages:=0
	if paged, ok := h.engine.(PagedSearcher); ok {
		var result search.PageResult
		result, err = paged.SearchPage(search.WithRegion(r.Context(),p.Region), q, number)
		hits = result.Hits
		hasNext = result.HasNext
 availablePages=result.AvailablePages
		if err == nil {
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
	case err != nil || len(hits) > search.PageSize || hasNext && (len(hits) != search.PageSize || number == search.MaxPages) || availablePages<0 || availablePages>search.MaxPages || availablePages>0&&(hasNext!=(number<availablePages)||len(hits)>0&&number>availablePages):
		w.Header().Set("Retry-After", "5")
		p.Message = "Поиск временно недоступен."
		h.render(w, 503, p)
	default:
        if t,ok:=w.(*trackedWriter);ok{t.empty=len(hits)==0}
		p.SearchTime = strconv.FormatFloat(time.Since(started).Seconds(),'f',3,64)
		if p.Suggestion!=""&&len(hits)>0{if corrected,e:=search.Parse(p.Suggestion);e==nil{plan=corrected}}
		p.Results = makeResults(hits, plan)
  if h.feedback!=nil&&number==1{for i:=range p.Results{if token:=h.feedback.Issue(p.Results[i].Host,i+1,time.Now());token!=""{p.Results[i].FeedbackURL="/search?feedback="+token}}}
 p.Pages=pageLinks(q,p.Region,false,number,availablePages)
        if number==1&&h.products!=nil&&search.ProductIntent(q){productQuery:=q;if p.Suggestion!=""{productQuery=p.Suggestion};if cards,e:=h.products.Find(r.Context(),productQuery,p.Region,8);e==nil{p.ProductCards=productViews(cards)}}
        if number==1&&h.observer!=nil{h.observer(r.Context(),q)}
		if number > 1 {
			p.Previous = regionalPageURL(q, number-1,p.Region)
		}
		if hasNext {
			p.Next = regionalPageURL(q, number+1,p.Region)
		}
		if len(hits) == 0 && number > 1 {
			p.Message = "На этой странице больше нет доступных документов. Вернитесь к предыдущей странице или повторите поиск."
		} else if len(hits) == 0 && len(p.ProductCards)==0 {
			p.Message = "В текущем индексе не найдено подходящих документов. Попробуйте сократить запрос или убрать ограничивающие операторы."
		}
		h.render(w, 200, p)
	}
}
func (h *Handler) render(w http.ResponseWriter, status int, p page) {
	if h.indexCoverage!=nil&&p.Info==""{p.Coverage=h.indexCoverage.Get()}
 p.CSSVersion=cssVersion;p.ProductsEnabled=h.products!=nil;p.ProductsURL=productPageURL(p.Query,1,p.Region);p.WebURL="/";if p.Query!=""{p.WebURL=regionalPageURL(p.Query,1,p.Region)};p.Regions=search.Regions();p.MapsURL="/maps";if p.Query!=""{q:=url.Values{"q":{p.Query}};if p.Region!=""&&p.Region!="Россия"{q.Set("city",p.Region)};p.MapsURL+="?"+q.Encode()};if p.Suggestion!=""{p.SuggestionURL=regionalPageURL(p.Suggestion,1,p.Region)}
 p.ChatURL=h.options.ChatOrigin+"/ai";p.Directory=h.directory;p.Wordstat=h.observer!=nil;p.Maps=h.maps;p.Beta=h.options.Beta;p.Portal=h.options.PortalOrigin;p.AI=h.options.AIOrigin
	var b bytes.Buffer
	if err := layout.Execute(&b, p); err != nil || b.Len()>512<<10 {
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
	if len(values["q"]) != 1 || len(values) > 4 {
		return 0, false
	}
	for key := range values {
		if key != "q" && key != "page" && key != "region" && key != "type" {
			return 0, false
		}
	}
	if v,ok:=values["type"];ok&&(len(v)!=1||v[0]!="products"){return 0,false}
 if v,ok:=values["region"];ok&&(len(v)!=1||!search.ValidRegion(v[0])){return 0,false}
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

func regionalPageURL(q string,n int,region string)string{if region==""{return pageURL(q,n)};v:=url.Values{"q":{q},"region":{region}};if n>1{v.Set("page",strconv.Itoa(n))};return "/search?"+v.Encode()}
