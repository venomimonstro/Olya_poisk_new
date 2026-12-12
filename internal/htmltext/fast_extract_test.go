package htmltext
import("strings";"testing")
func TestSelectiveAttributesAndLateRobots(t *testing.T){
 raw:=[]byte("<head><title>Useful &amp; safe</title></head><body><div class='cookie-banner' data-huge='"+strings.Repeat("x",4000)+"'>hidden</div><p>Useful body</p><script>var secret=123;</script><a href='/next' data-state='"+strings.Repeat("z",4000)+"'>next</a><svg><g data-x='junk'><meta name='robots' content='noindex,nofollow'></g></svg></body>")
 got,e:=Extract(raw,headers(),"https://example.org/")
 if e!=nil||!got.Restricted||!got.NoFollow||len(got.Links)!=0||got.Input.Title!="Useful & safe"||strings.Contains(got.Input.Body,"hidden")||strings.Contains(got.Input.Body,"secret"){t.Fatal(got,e)}
}
func BenchmarkExtractFrameworkNoise(b *testing.B){
 raw:=[]byte("<head><title>Useful</title></head><body><main>"+strings.Repeat("<div data-state='"+strings.Repeat("x",256)+"' style='color:red' onclick='doIt()'><p>Полезная информация для поиска и характеристики товара.</p></div>",600)+"</main></body>")
 h:=headers();b.ReportAllocs();b.SetBytes(int64(len(raw)));b.ResetTimer()
 for i:=0;i<b.N;i++{if _,e:=Extract(raw,h,"https://example.org/");e!=nil{b.Fatal(e)}}
}
