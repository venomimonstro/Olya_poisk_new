package discovery
import("net/http";"strings";"testing";"github.com/venomimonstro/Olya_poisk_new/internal/fetch")
func TestProbeQuality(t *testing.T){
 const u="https://example.ru/"
 body:=strings.Repeat("Компания производит качественное оборудование для предприятий и обеспечивает техническое обслуживание клиентов. Наши инженеры проектируют станки, насосы, компрессоры, вентиляционные установки, системы управления и измерительные приборы. Сервисные специалисты выполняют диагностику, ремонт, настройку, монтаж, обучение операторов, поставку комплектующих, консультации и гарантийное сопровождение. Производственный цех оснащён современными лабораториями. ",3)
 for _,v:=range []struct{title,body,meta,want string}{
 {"Производство оборудования",body,"",""},
 {"Производство оборудования","Короткий текст","","weak_content"},
 {"Производство оборудования",body,`<meta name="robots" content="noindex">`,"noindex"},
 {"Порно видео онлайн",body,"","adult_media"},
 {"Оборудование",strings.Repeat("spam ",200),"","weak_content"},
 }{
 html:="<html><head><title>"+v.title+"</title>"+v.meta+"</head><body><h1>"+v.title+"</h1><p>"+v.body+"</p></body></html>"
 _,_,got:=probeContent(fetch.Result{URL:u,Status:200,Header:http.Header{"Content-Type":{"text/html; charset=utf-8"}},Body:[]byte(html)},u,80)
 if got!=v.want{t.Fatal(v.title,got,v.want)}
 }
}
