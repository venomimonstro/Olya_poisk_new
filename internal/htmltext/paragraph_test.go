package htmltext
import("strings";"testing";"github.com/venomimonstro/Olya_poisk_new/internal/document")
func TestSnippetParagraph(t *testing.T){
 raw:=[]byte("<body><nav>Главная Новости Каталог</nav><main><h1>BMW X5</h1><p>BMW X5 оснащается современными двигателями и имеет несколько вариантов комплектации.</p><p>Другой текст.</p></main></body>")
 got,e:=Extract(raw,headers(),"https://example.org/");if e!=nil{t.Fatal(e)}
 p,e:=document.Prepare(got.Input);if e!=nil||!strings.HasPrefix(p.Snippet,"BMW X5 оснащается")||strings.Contains(p.Snippet,"Каталог"){t.Fatal(p,e)}
}
