// Package identity implements email proof and opaque server-side sessions.
// Neither OTP nor the plaintext session credential is persisted.
package identity

import (
 "crypto/hmac"
 "crypto/rand"
 "crypto/sha256"
 "encoding/base64"
 "encoding/hex"
 "errors"
 "fmt"
 "math/big"
 "regexp"
 "strings"
)

var ErrDenied=errors.New("authentication denied")
var ErrRate=errors.New("authentication rate limited")
var localPart=regexp.MustCompile(`^[a-z0-9][a-z0-9._+-]{0,62}[a-z0-9]// Package identity implements email proof and opaque server-side sessions.
// Neither OTP nor the plaintext session credential is persisted.
package identity

import (
 "crypto/hmac"
 "crypto/rand"
 "crypto/sha256"
 "encoding/base64"
 "encoding/hex"
 "errors"
 "fmt"
 "math/big"
 "regexp"
 "strings"
)

var ErrDenied=errors.New("authentication denied")
var ErrRate=errors.New("authentication rate limited")
)
var domainLabel=regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?// Package identity implements email proof and opaque server-side sessions.
// Neither OTP nor the plaintext session credential is persisted.
package identity

import (
 "crypto/hmac"
 "crypto/rand"
 "crypto/sha256"
 "encoding/base64"
 "encoding/hex"
 "errors"
 "fmt"
 "math/big"
 "regexp"
 "strings"
)

var ErrDenied=errors.New("authentication denied")
var ErrRate=errors.New("authentication rate limited")
)
var shortLocal=regexp.MustCompile(`^[a-z0-9]$`)
var noncePattern=regexp.MustCompile(`^[a-f0-9]{32}$`)
var codePattern=regexp.MustCompile(`^[0-9]{8}$`)

func NormalizeEmail(raw string)(string,error){
 if len(raw)<8||len(raw)>254||raw!=strings.TrimSpace(raw){return "",ErrDenied}
 raw=strings.ToLower(raw)
 local,domain,ok:=strings.Cut(raw,"@")
 if !ok||len(domain)>253||(!localPart.MatchString(local)&&!shortLocal.MatchString(local))||strings.Contains(local,".."){return "",ErrDenied}
 labels:=strings.Split(domain,".");if len(labels)<2||len(labels[len(labels)-1])<2{return "",ErrDenied}
 for _,label:=range labels{if !domainLabel.MatchString(label){return "",ErrDenied}}
 if last:=labels[len(labels)-1];last[0]<'a'||last[0]>'z'{return "",ErrDenied}
 return raw,nil
}
func RandomID()(string,error){
 var b [16]byte
 if _,e:=rand.Read(b[:]);e!=nil{return "",e};return hex.EncodeToString(b[:]),nil
}
func RandomUUID()(string,error){
 var b [16]byte
 if _,e:=rand.Read(b[:]);e!=nil{return "",e}
 b[6]=(b[6]&15)|64;b[8]=(b[8]&63)|128
 return fmt.Sprintf("%x-%x-%x-%x-%x",b[:4],b[4:6],b[6:8],b[8:10],b[10:]),nil
}
func NewCode()(string,error){
 n,e:=rand.Int(rand.Reader,big.NewInt(100000000));if e!=nil{return "",e};return fmt.Sprintf("%08d",n.Int64()),nil
}
func CodeDigest(key []byte,id,email,code string)([32]byte,error){
 if len(key)!=32||!noncePattern.MatchString(id)||!codePattern.MatchString(code){return [32]byte{},ErrDenied}
 canonical,e:=NormalizeEmail(email);if e!=nil||canonical!=email{return [32]byte{},ErrDenied}
 h:=hmac.New(sha256.New,key)
 h.Write([]byte("oly-login-v1\x00"+id+"\x00"+email+"\x00"+code))
 var sum [32]byte;copy(sum[:],h.Sum(nil));return sum,nil
}
func DecodeKey(raw string)([]byte,error){
 b,e:=base64.RawURLEncoding.Strict().DecodeString(raw);if e!=nil||len(b)!=32{return nil,ErrDenied};return b,nil
}
func NewSession()(string,[32]byte,error){
 var b [32]byte
 if _,e:=rand.Read(b[:]);e!=nil{return "",[32]byte{},e}
 token:=base64.RawURLEncoding.EncodeToString(b[:])
 return token,sha256.Sum256(b[:]),nil
}
func SessionDigest(token string)([32]byte,error){
 if len(token)!=43{return [32]byte{},ErrDenied}
 b,e:=DecodeKey(token);if e!=nil{return [32]byte{},e};return sha256.Sum256(b),nil
}
