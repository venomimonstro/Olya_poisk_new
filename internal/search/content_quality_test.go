package search

import("context";"errors";"reflect";"strings";"testing";"time")
func qualityHit(id,origin int64)Hit{return Hit{DocumentID:id,RevisionID:id+100,SiteID:origin,Host:"site.example",URL:"https://site.example/"+string(rune('a'+id)),Title:"ремонт"}}
func qsignal(origin int64,flags int,hash string)QualitySignal{return QualitySignal{OriginID:origin,Flags:flags,Tokens:150,BodyHash:strings.Repeat(hash,64)}}
func TestContentQualityPool(t *testing.T){
 a,b,c,d:=qualityHit(1,1),qualityHit(2,1),qualityHit(3,1),qualityHit(4,2)
 spam,dup,good,other:=qsignal(1,18,"a"),qsignal(1,0,"b"),qsignal(1,0,"b"),qsignal(2,0,"b")
 pool:=[]PoolCandidate{{a,1,&spam},{b,.98,&dup},{c,.97,&good},{d,.96,&other}}
 before,after,e:=CompareQualityPool(pool,"site.example",4)
 if e!=nil||!reflect.DeepEqual(before,[]Hit{a,b,c,d})||!reflect.DeepEqual(after,[]Hit{b,d,c,a}){t.Fatal(before,after,e)}
 // Cross-origin identical text never incurs a duplicate penalty.
 good.Product=true;good.ProductKey="";dup.Product=true;dup.ProductKey=""
 _,after,e=CompareQualityPool(pool,"site.example",4)
 if e!=nil||after[1]!=c{t.Fatal(after,e)}
}
type qualityFunc func(context.Context,[]Revision)(map[Revision]QualitySignal,error)
func(f qualityFunc)LoadQuality(c context.Context,r []Revision)(map[Revision]QualitySignal,error){return f(c,r)}
func TestQualityGateAndFallback(t *testing.T){
 a,b:=qualityHit(1,1),qualityHit(2,2)
 s:=qsignal(1,18,"a");r:=rankRegistry(t,a,b)
 e,_:=New(backendFunc(func(context.Context,[]Term,[]Term,string,int)([]Hit,error){return []Hit{a,b},nil}),r,1)
 fail:=false;calls:=0
 e.SetQualitySource(qualityFunc(func(ctx context.Context,rs []Revision)(map[Revision]QualitySignal,error){
  calls++;d,ok:=ctx.Deadline();if !ok||time.Until(d)>40*time.Millisecond||len(rs)!=2{t.Fatal("unbounded read",rs)}
  if fail{return nil,errors.New("offline")};return map[Revision]QualitySignal{{DocumentID:a.DocumentID,RevisionID:a.RevisionID}:s},nil
 }))
 p,err:=e.SearchPage(context.Background(),"ремонт",1);if err!=nil||len(p.Hits)!=2||p.Hits[0]!=b{t.Fatal(p,err)}
 h,err:=e.Search(context.Background(),"ремонт");if err!=nil||h[0]!=a||calls!=1{t.Fatal(h,err,calls)}
 fail=true;p,err=e.SearchPage(context.Background(),"ремонт",1);if err!=nil||p.Hits[0]!=a||calls!=2{t.Fatal(p,err,calls)}
}
