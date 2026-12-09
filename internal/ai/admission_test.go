package ai

import (
 "net/http"
 "net/http/httptest"
 "testing"

 "github.com/venomimonstro/Olya_poisk_new/internal/identity"
)

// A full admission gate must reject valid-looking sessions before touching
// the DB, including GET drafts. nil DB makes accidental access fail the test.
func TestAdmissionBeforeSessionDB(t *testing.T) {
 h:=&Web{slots:make(chan struct{},2)}
 h.slots<-struct{}{};h.slots<-struct{}{}
 token,_,err:=identity.NewSession();if err!=nil{t.Fatal(err)}
 for _,method:=range []string{"GET","POST"}{
  r:=httptest.NewRequest(method,"/workspace/ai",nil)
  r.AddCookie(&http.Cookie{Name:"__Host-oly_session",Value:token})
  w:=httptest.NewRecorder();h.ServeHTTP(w,r)
  if w.Code!=429||w.Header().Get("Retry-After")!="2"{t.Fatal(method,w.Code)}
 }
}
