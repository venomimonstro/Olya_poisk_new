package websearch

import (
 "strings"
 "testing"
)

func TestSitePresentation(t *testing.T) {
 icon, path := sitePresentation("www.example.org", "https://www.example.org/catalog/item?private=1#secret")
 if icon != "E" || path != " / catalog / item" { t.Fatal(icon, path) }
 for _, raw := range []string{"javascript:alert(1)", "https://evil.org/a", "https://user@www.example.org/a", "https://www.example.org/"} {
  if _, p := sitePresentation("www.example.org", raw); p != "" { t.Fatal(raw, p) }
 }
 _, p := sitePresentation("example.org", "https://example.org/"+strings.Repeat("a", 400))
 if len(p) > 110 || !strings.HasSuffix(p, "…") { t.Fatal(p) }
}

func TestDraftQuery(t *testing.T) {
 for _, raw := range []string{"q=ремонт+квартир", "q=+test+"} {
  if q, ok := draftQuery(raw); !ok || q == "" { t.Fatal(raw, q) }
 }
 for _, raw := range []string{"", "q=", "q=a&q=b", "q=a&model=x", "q=%FF", "q=%00", "q=a%0Ab", "q="+strings.Repeat("a", 257), "q=%ZZ"} {
  if q, ok := draftQuery(raw); ok { t.Fatal(raw, q) }
 }
}
