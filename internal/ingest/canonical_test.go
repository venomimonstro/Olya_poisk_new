package ingest
import("testing";"crypto/sha256";"encoding/hex")
func TestCanonicalHint(t *testing.T){
 a:="https://example.org/a";b:="https://example.org/b"
 sum:=sha256.Sum256([]byte(b))
 if canonicalHint(a,b)!=hex.EncodeToString(sum[:]){t.Fatal("valid same origin hint")}
 for _,bad:=range []string{"","http://example.org/b","https://other.example/b","https://example.org/b?region=1","https://example.org/b#x","/b","https://user@example.org/b"}{
  if canonicalHint(a,bad)!=""{t.Fatal(bad)}
 }
}
