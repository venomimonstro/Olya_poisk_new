package fetch

import (
 "io"
 "net/http"
 "strings"
 "testing"
)
func TestSitemapMedia(t *testing.T){
 for _,tc:=range []struct{media string;kind Kind;ok bool}{
  {"application/xml",Sitemap,true},{"text/xml; charset=utf-8",Sitemap,true},
  {"text/html",Sitemap,false},{"application/gzip",Sitemap,false},{"application/xml",Page,false},
 }{
  resp:=&http.Response{Header:http.Header{"Content-Type":{tc.media}},Body:io.NopCloser(strings.NewReader("<urlset/>")),ContentLength:9}
  _,e:=readBounded(resp,tc.kind);if (e==nil)!=tc.ok{t.Fatal(tc,e)}
 }
}
