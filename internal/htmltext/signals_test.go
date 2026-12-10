package htmltext

import (
 "strings"
 "testing"
)
func TestHeadingCMSExtraction(t *testing.T){
 raw:=[]byte("<html><head><meta name='generator' content='WordPress 6.9'><link rel='stylesheet' href='/wp-content/theme.css'></head><body><h1>Главный <em>заголовок</em></h1><p>Описание</p><h2>Раздел</h2><template><h1>Не индексировать</h1></template><p>Текст</p></body></html>")
 r,e:=Extract(raw,headers(),"https://example.org/")
 if e!=nil||r.Input.Headings!="Главный заголовок | Раздел"||r.Input.CMS!="wordpress"||r.Input.CMSConfidence!=2||strings.Contains(r.Input.Headings,"Описание"){t.Fatal(r,e)}
}
