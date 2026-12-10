package ingest

import (
 "crypto/sha256"
 "encoding/hex"
 "net/url"
 "github.com/venomimonstro/Olya_poisk_new/internal/registry"
)

// Only exact normalized same-origin hints are retained. The target is not
// fetched or admitted by this function, and its content is not trusted.
func canonicalHint(source,target string)string{
 if target==""{return ""}
 n,e:=registry.Normalize(target);if e!=nil||n!=target{return ""}
 a,e:=url.Parse(source);if e!=nil{return ""}
 b,e:=url.Parse(n);if e!=nil||a.Scheme!=b.Scheme||a.Host!=b.Host||b.RawQuery!=""||b.ForceQuery||b.Fragment!=""{return ""}
 sum:=sha256.Sum256([]byte(n));return hex.EncodeToString(sum[:])
}
