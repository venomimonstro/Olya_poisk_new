package mapsimport
import("testing";"time";"encoding/json";"github.com/venomimonstro/Olya_poisk_new/internal/maps")
func Test2GISRecord(t *testing.T){
 c,_:=maps.FindCity("moscow")
 raw:=json.RawMessage(`{"id":"123","type":"branch","name":"Кафе","point":{"lat":55.75,"lon":37.62},"address_name":"Тверская, 1","rubrics":[{"name":"Кафе"}],"contact_groups":[{"contacts":[{"type":"website","value":"https://example.ru/?utm=x"},{"type":"phone","value":"+74951234567"},{"type":"email","value":"info@example.ru"}]}]}`)
 r,e:=Parse(raw,c,"",time.Now());if e!=nil||r.Host!="example.ru"||r.Category!="food"||r.Phone==""||r.Email==""||r.Website!="https://example.ru/"{t.Fatal(r,e)}
 if _,e=Parse(raw,c,"auto",time.Now());e==nil{t.Fatal("incorrect category")}
 c,_=maps.FindCity("spb");if _,e=Parse(raw,c,"",time.Now());e==nil{t.Fatal("incorrect city")}
 if _,h:=website("https://vk.com/test");h!=""{t.Fatal("social domain")}
}
