package workspaceweb

import (
 "context"
 "net/http"
 "net/http/httptest"
 "strings"
 "testing"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/identity"
 "github.com/venomimonstro/Olya_poisk_new/internal/webmaster"
)

type sitemapStore struct{reportStore; maps int}
func(s *sitemapStore) Sitemaps(_ context.Context,_ string,project,property string)([]webmaster.SitemapRow,error){
 s.maps++
 if project!=own||property!=challenge{return nil,webmaster.ErrProof}
 n,partial,now:=12,true,time.Now()
 return []webmaster.SitemapRow{{URL:"https://example.org/sitemap.xml",Queue:"failed",Depth:1,Attempts:5,Entries:&n,Partial:&partial,CheckedAt:&now,DueAt:now}},nil
}
func TestSitemapDashboard(t *testing.T){
 s:=&sitemapStore{reportStore:reportStore{fakeStore:fakeStore{role:"seo"},confirmed:true}}
 h,e:=New(s,"https://id.example.org",fakeDNS{},1);if e!=nil{t.Fatal(e)}
 session,_,e:=identity.NewSession();if e!=nil{t.Fatal(e)}
 get:=func(path string)*httptest.ResponseRecorder{
 r:=httptest.NewRequest("GET",path,nil);r.AddCookie(&http.Cookie{Name:sessionName,Value:session})
 w:=httptest.NewRecorder();h.ServeHTTP(w,r);return w
 }
 base:="/workspace/sitemaps?project="+own+"&property="+challenge
 if w:=get("/workspace?project="+own);w.Code!=200||!strings.Contains(w.Body.String(),"/workspace/sitemaps?"){t.Fatal(w.Code)}
 for _,tc:=range []struct{name,role,path string;verified bool;status int}{
 {"foreign property","seo","/workspace/sitemaps?project="+own+"&property="+other,true,403},
 {"foreign project","seo","/workspace/sitemaps?project="+other+"&property="+challenge,true,403},
 {"viewer","viewer",base,true,403},
 {"unverified","seo",base,false,403},
 {"duplicate query","seo",base+"&property="+challenge,true,400},
 {"extra query","seo",base+"&days=7",true,400},
 }{t.Run(tc.name,func(t *testing.T){
 s.role,s.confirmed=tc.role,tc.verified
 w:=get(tc.path);if w.Code!=tc.status||s.maps!=0{t.Fatal(w.Code,s.maps)}
 })}
 s.role,s.confirmed="seo",true
 w:=get(base)
 if w.Code!=200||s.maps!=1||s.calls!=0||!strings.Contains(w.Body.String(),"https://example.org/sitemap.xml")||!strings.Contains(w.Body.String(),"Частичная обработка")||!strings.Contains(w.Body.String(),"Лимит попыток исчерпан"){t.Fatal(w.Code,s.maps,s.calls,w.Body.String())}
 if w.Header().Get("Cache-Control")!="no-store"{t.Fatal("cache header")}
}
