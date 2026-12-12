package maps
import("html";"context";"net/http/httptest";"strings";"testing")
type mapStub func(context.Context,Filter)([]Place,error)
func(f mapStub)Nearby(c context.Context,p Filter)([]Place,error){return f(c,p)}
func TestMapR37DeepLink(t *testing.T){
 h,e:=NewWeb(mapStub(func(ctx context.Context,f Filter)([]Place,error){if f.Query!="кафе"||f.Latitude<59||f.Latitude>60{t.Fatal(f)};return []Place{{ID:1,Name:"Кафе",Category:"food",Region:"Санкт-Петербург",Phone:"+78121234567",Latitude:f.Latitude,Longitude:f.Longitude}},nil}),false,"");if e!=nil{t.Fatal(e)}
 w:=httptest.NewRecorder();h.ServeHTTP(w,httptest.NewRequest("GET","/maps?q=%D0%BA%D0%B0%D1%84%D0%B5&city=spb",nil))
 if w.Code!=200{t.Fatalf("map HTTP status: %d",w.Code)}
 if !strings.Contains(html.UnescapeString(w.Body.String()),"Телефон: +78121234567"){t.Fatal("rendered phone missing")}
 if !strings.Contains(w.Body.String(),"OpenStreetMap"){t.Fatal("map attribution missing")}
 if !strings.Contains(w.Body.String(),"&#43;78121234567"){t.Fatal("expected standard HTML escaping of phone")}
}
