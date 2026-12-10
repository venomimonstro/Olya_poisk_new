package htmltext
import("strings";"testing")
func TestArticleHeaderIsContent(t *testing.T){
 raw:=[]byte("<body><header>Сайт</header><main><article><header><h1>BMW X5</h1></header><div class='cookie-banner'>Шум</div><p>Обзор двигателя и комплектации автомобиля.</p></article></main></body>")
 r,e:=Extract(raw,headers(),"https://example.org/");if e!=nil||r.Input.Title!="BMW X5"||strings.Contains(r.Input.Body,"Шум")||strings.Contains(r.Input.Body,"Сайт"){t.Fatal(r,e)}
}
