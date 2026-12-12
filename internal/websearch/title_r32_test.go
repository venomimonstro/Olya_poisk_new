package websearch
import("strings";"testing";"unicode/utf8";"github.com/venomimonstro/Olya_poisk_new/internal/search")
func TestR32TitleBound(t *testing.T){
 s:=strings.Repeat("купить морепродукты, ",100)
 if got:=displayTitle(s);utf8.RuneCountInString(got)>110||!strings.HasSuffix(got,"…"){t.Fatal(got)}
 p,_:=search.Parse("авито")
 rows:=makeResults([]search.Hit{{Host:"example.org",Title:s}},p)
 n:=0;for _,part:=range rows[0].TitleParts{n+=utf8.RuneCountInString(part.Text)}
 if n>110||len(rows[0].SnippetParts)!=0{t.Fatal(n)}
}
