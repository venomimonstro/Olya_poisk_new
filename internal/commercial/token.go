package commercial

import (
 "crypto/rand"
 "crypto/sha256"
 "encoding/base64"
 "encoding/hex"
 "errors"
 "regexp"
 "strings"
)
var ErrDenied=errors.New("access denied")
var ErrQuota=errors.New("request quota exhausted")
var idPattern=regexp.MustCompile(`^[a-f0-9]{16}$`)
type Key struct{ID string;Digest [32]byte}
// Generate returns the plaintext once. Only Key is persisted.
func Generate()(Key,string,error){
 var id [8]byte;var secret [32]byte
 if _,e:=rand.Read(id[:]);e!=nil{return Key{},"",e}
 if _,e:=rand.Read(secret[:]);e!=nil{return Key{},"",e}
 k:=hex.EncodeToString(id[:]);token:="oly_"+k+"."+base64.RawURLEncoding.EncodeToString(secret[:])
 return Key{k,sha256.Sum256([]byte(token))},token,nil
}
func Parse(token string)(Key,error){
 if len(token)!=64||!strings.HasPrefix(token,"oly_"){return Key{},ErrDenied}
 id,secret,ok:=strings.Cut(token[4:],".")
 if !ok||!idPattern.MatchString(id)||len(secret)!=43{return Key{},ErrDenied}
 raw,e:=base64.RawURLEncoding.Strict().DecodeString(secret)
 if e!=nil||len(raw)!=32{return Key{},ErrDenied}
 return Key{id,sha256.Sum256([]byte(token))},nil
}
