package search
import("context";"testing")
func TestExactOriginScope(t *testing.T){
 b:=backendFunc(func(_ context.Context,_ []Term,_ []Term,site string,_ int)([]Hit,error){
 if site!="example.com"{t.Fatal(site)}
 return []Hit{{1,10,1,"example.com","https://example.com/a","test",""},{2,20,2,"example.com","http://example.com/a","test",""},{3,30,3,"other.com","https://other.com/a","test",""},{4,40,4,"sub.example.com","https://sub.example.com/a","test",""}},nil
 })
 p:=policyFunc(func(rs []Revision)([]bool,error){out:=make([]bool,len(rs));for i:=range out{out[i]=true};return out,nil})
 e,_:=New(b,p,1)
 hits,err:=e.SearchOrigin(context.Background(),"test","https://example.com");if err!=nil||len(hits)!=1||hits[0].DocumentID!=1{t.Fatal(hits,err)}
 if _,err=e.SearchOrigin(context.Background(),"test site:other.com","https://example.com");err==nil{t.Fatal("scope override")}
 if _,err=e.SearchOrigin(context.Background(),"test","http://example.com");err==nil{t.Fatal("unsupported scope")}
}
