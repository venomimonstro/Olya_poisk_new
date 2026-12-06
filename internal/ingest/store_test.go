package ingest
import "testing"
func TestValidateJob(t *testing.T){
 j:=Job{1,2,3,4,"12345678-1234-1234-1234-123456789abc","https://example.com/"}
 if o,e:=validate(j);e!=nil||o!="https://example.com"{t.Fatal(o,e)}
 j.URL="https://example.com/#fragment";if _,e:=validate(j);e==nil{t.Fatal("noncanonical")}
 j.URL="https://example.com/";j.Generation=0;if _,e:=validate(j);e==nil{t.Fatal("missing fencing")}
}
