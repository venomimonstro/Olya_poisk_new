package ai
import("testing";"strings")
func TestCatalogPrice(t *testing.T){
 rows,e:=parseCatalog([]byte(`{"data":[{"id":"test/chat","name":"Test","type":"chat","top_provider":{"pricing":{"currency":"RUB","prompt_per_million":"20","completion_per_million":"80"}}},{"id":"test/image","type":"image"}]}`))
 if e!=nil||len(rows)!=1||!strings.Contains(rows[0].Estimate,"0.0100")||!strings.Contains(rows[0].Estimate,"0.0400"){t.Fatal(rows,e)}
 if truncateChars("Привет",3)!="При"{t.Fatal("rune limit")}
}
