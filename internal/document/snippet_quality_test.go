package document
import("strings";"testing")
func TestDescriptionAndTemplateNoise(t *testing.T){
 desc:="BMW X5: характеристики двигателя, комплектации и обзор автомобиля."
 p,e:=Prepare(Input{Title:"BMW X5",Description:desc,Body:"{{notifications.count}} Полезный текст страницы."})
 if e!=nil||p.Snippet!=desc||strings.Contains(p.Body,"notifications"){t.Fatal(p,e)}
}
