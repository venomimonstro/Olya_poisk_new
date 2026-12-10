package websearch

import (
 "context"
 "html"
 "net/http/httptest"
 "net/url"
 "regexp"
 "strings"
 "testing"

 "github.com/venomimonstro/Olya_poisk_new/internal/search"
)

type suggestionStub struct{ result search.SearchResult; err error; calls int }
func(s *suggestionStub) Search(context.Context,string)([]search.Hit,error){panic("legacy search called")}
func(s *suggestionStub) SearchDetailed(_ context.Context,q string)(search.SearchResult,error){s.calls++;return s.result,s.err}
func TestSuggestionRendering(t *testing.T){
 for _,tc:=range []struct{name,suggestion string;hits []search.Hit;err error;status int;visible bool}{
  {"verified","ремонт квартиры",nil,nil,200,true},
  {"same","ghbdtn",nil,nil,200,false},
  {"invalid","OR",nil,nil,200,false},
  {"exact results","привет",[]search.Hit{{Title:"exact",URL:"https://example.org/"}},nil,200,false},
  {"unavailable","привет",nil,search.ErrUnavailable,503,false},
 }{t.Run(tc.name,func(t *testing.T){
  s:=&suggestionStub{result:search.SearchResult{Hits:tc.hits,Suggestion:tc.suggestion},err:tc.err};h,e:=New(s);if e!=nil{t.Fatal(e)}
  w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","/search?q=ghbdtn",nil));body:=w.Body.String()
  if w.Code!=tc.status||s.calls!=1||strings.Contains(body,"Возможно, вы имели в виду:")!=tc.visible||!strings.Contains(body,`value="ghbdtn"`){t.Fatal(w.Code,body)}
  if tc.visible{m:=regexp.MustCompile(`<p class="notice">Возможно, вы имели в виду: <a href="(/search\?q=[^"]+)"`).FindStringSubmatch(body);if len(m)!=2{t.Fatal(body)};u,e:=url.Parse(html.UnescapeString(m[1]));if e!=nil||u.Query().Get("q")!=tc.suggestion||len(u.Query())!=1{t.Fatal(m,e)}}
 })}
}
