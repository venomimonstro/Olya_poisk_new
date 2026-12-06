package business
import("strings";"testing";"time")
func TestImportValidation(t *testing.T){
 now:=time.Date(2026,12,6,0,0,0,0,time.UTC)
 raw:=`{"organization_id":"org-1","branch_id":"b-1","name":"Автосервис","website":"https://example.org/","category":"auto","cms":"wordpress","region":"moscow","address":"Тестовый адрес","latitude":55.7,"longitude":37.6,"observed_at":"2026-12-01T00:00:00Z"}`
 rows,e:=ParseJSONL(strings.NewReader(raw),now);if e!=nil||len(rows)!=1{t.Fatal(rows,e)}
 for _,bad:=range []string{raw+"\n"+raw,strings.Replace(raw,"55.7","100",1),strings.Replace(raw,"https://example.org/","javascript:bad",1),strings.Replace(raw,"2026-12-01","2027-01-01",1),strings.Replace(raw,`"cms":"wordpress"`,`"cms":"wordpress","private_email":"x@y.org"`,1)}{
 if _,e:=ParseJSONL(strings.NewReader(bad),now);e==nil{t.Fatal("invalid input accepted")}
 }
}
func TestFilter(t *testing.T){
 if !(Filter{CMS:"wordpress",Region:"moscow",Limit:50}).Valid(){t.Fatal("valid filter rejected")}
 for _,f:=range []Filter{{Limit:10},{CMS:"wordpress",Limit:51},{Category:"a' OR 1=1",Limit:10},{Host:"https://example.org",Limit:10},{Query:"test",After:-1,Limit:10}}{if f.Valid(){t.Fatal(f)}}
}
