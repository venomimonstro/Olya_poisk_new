package websearch
import("strings";"testing";"unicode/utf8")
func TestR34SnippetMaximum(t *testing.T){
 raw:=strings.Repeat("длинныйтекст",40)+" авито "+strings.Repeat("слово",100)
 got:=displaySnippet(raw,map[string]bool{"авито":true})
 if utf8.RuneCountInString(got)>230{t.Fatal("oversize",utf8.RuneCountInString(got))}
 if got:=displaySnippet("описание\u202e сайта",nil);strings.ContainsRune(got,'\u202e'){t.Fatal("bidi control")}
}
