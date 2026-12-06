package workspaceweb
import("context";"net/http";"net/http/httptest";"strings";"testing";"github.com/venomimonstro/Olya_poisk_new/internal/identity";"github.com/venomimonstro/Olya_poisk_new/internal/webmaster")
type reportStore struct{fakeStore;calls int;confirmed bool}
func(s *reportStore)Properties(context.Context,string,string)([]webmaster.Property,error){return []webmaster.Property{{ID:challenge,Origin:"https://example.org",Verified:s.confirmed}},nil}
func(s *reportStore)Report(_ context.Context,_ string,p,id string,days int)(webmaster.Report,error){
 s.calls++;if p!=own||id!=challenge||days!=7{return webmaster.Report{},webmaster.ErrProof}
 return webmaster.Report{Coverage:webmaster.Coverage{Registered:true,Approved:true,Known:42,Published:17,Paused:3},Pageviews:56,Goals:2,Days:[]webmaster.Day{{Date:"2026-12-06",Pageviews:56,Goals:2}}},nil
}
func TestReportScope(t *testing.T){
 s:=&reportStore{fakeStore:fakeStore{role:"owner"},confirmed:true};h,e:=New(s,"https://id.example.org",fakeDNS{},1);if e!=nil{t.Fatal(e)}
 token,_,e:=identity.NewSession();if e!=nil{t.Fatal(e)}
 get:=func(p,id,days string)*httptest.ResponseRecorder{
 r:=httptest.NewRequest("GET","/workspace/report?project="+p+"&property="+id+"&days="+days,nil)
 r.AddCookie(&http.Cookie{Name:sessionName,Value:token})
 w:=httptest.NewRecorder();h.ServeHTTP(w,r);return w
 }
 if w:=get(own,other,"7");w.Code!=403||s.calls!=0{t.Fatal("foreign property",w.Code)}
 if w:=get(other,challenge,"7");w.Code!=403||s.calls!=0{t.Fatal("foreign project",w.Code)}
 if w:=get(own,challenge,"365");w.Code!=400||s.calls!=0{t.Fatal("period",w.Code)}
 s.fakeStore.role="viewer"
 if w:=get(own,challenge,"7");w.Code!=403||s.calls!=0{t.Fatal("viewer",w.Code)}
 s.fakeStore.role="analyst";s.confirmed=false
 if w:=get(own,challenge,"7");w.Code!=403||s.calls!=0{t.Fatal("unverified",w.Code)}
 s.confirmed=true
 w:=get(own,challenge,"7")
 if w.Code!=200||s.calls!=1||!strings.Contains(w.Body.String(),"Опубликовано")||!strings.Contains(w.Body.String(),">17<")||!strings.Contains(w.Body.String(),"Приостановлено: 3")||!strings.Contains(w.Body.String(),">56<"){t.Fatal("report missing",w.Code)}
}
