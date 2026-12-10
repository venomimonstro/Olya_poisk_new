package htmltext
import("strings";"testing")
func TestChromeAndFormAreNotIndexed(t *testing.T){
 raw:=[]byte("<body><header><nav>Меню <a href='/category'>Категория</a></nav></header><h1>BMW X5</h1><p>Описание автомобиля и характеристики двигателя.</p><h2>Комплектации</h2><form>Пароль<input></form><footer>Подвал</footer></body>")
 r,e:=Extract(raw,headers(),"https://example.org/");if e!=nil{t.Fatal(e)}
 if r.Input.Title!="BMW X5"||r.Input.Headings!="BMW X5 | Комплектации"||strings.Contains(r.Input.Body,"Меню")||strings.Contains(r.Input.Body,"Пароль")||strings.Contains(r.Input.Body,"Подвал"){t.Fatal(r)}
}
