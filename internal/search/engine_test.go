package search
import("context";"errors";"testing")
type backendFunc func(context.Context,[]Term,[]Term,string,int)([]Hit,error)
func(f backendFunc)Retrieve(c context.Context,t,x []Term,s string,n int)([]Hit,error){return f(c,t,x,s,n)}
type policyFunc func([]Revision)([]bool,error)
func(f policyFunc)Check(r []Revision)([]bool,error){return f(r)}
func TestPlan(t *testing.T){
 p,e:=Parse(`ремонт "BMW X5" OR сервис -бесплатно site:Example.com`);if e!=nil||len(p.Branches)!=2||p.Site!="example.com"||p.Branches[0][1].Text!="bmw x5"||!p.Branches[0][1].Phrase||len(p.Excluded)!=1{t.Fatal(p,e)}
 for _,q:=range []string{"","OR test","test OR","-test","site:example.com","test site:../bad","test \"open","***"}{if _,e:=Parse(q);e==nil{t.Fatal(q)}}
}
func TestSearchPolicyAndFusion(t *testing.T){
 b:=backendFunc(func(_ context.Context,terms,excluded []Term,site string,n int)([]Hit,error){return []Hit{{1,10,1,"example.com","https://example.com/a","ремонт",""},{2,20,2,"other.com","https://other.com/b","сервис",""},{1,9,1,"example.com","https://example.com/a","old",""}},nil})
 calls:=0;p:=policyFunc(func(rs []Revision)([]bool,error){calls++;a:=make([]bool,len(rs));for i,r:=range rs{a[i]=r.RevisionID!=9&&(calls==1||r.DocumentID!=2)};return a,nil})
 e,_:=New(b,p,2);got,err:=e.Search(context.Background(),"ремонт OR сервис");if err!=nil||len(got)!=1||got[0].RevisionID!=10{t.Fatal(got,err)}
}
func TestUnavailable(t *testing.T){
 b:=backendFunc(func(context.Context,[]Term,[]Term,string,int)([]Hit,error){return nil,nil});p:=policyFunc(func([]Revision)([]bool,error){return nil,errors.New("stale")});e,_:=New(b,p,1);if _,err:=e.Search(context.Background(),"test");!errors.Is(err,ErrUnavailable){t.Fatal(err)}
}
