// Package webmaster implements scoped, expiring property ownership challenges.
// It does not grant membership or write permissions without an authorized
// database transaction that revalidates the challenge and account.
package webmaster

import (
 "context"
 "crypto/rand"
 "crypto/sha256"
 "crypto/subtle"
 "encoding/base64"
 "errors"
 "net"
 "net/url"
 "strings"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/registry"
)

const Prefix="oly-verification="
const Lifetime=24*time.Hour
const FilePath="/.well-known/oly-verification.txt"
type Method string
const(DNS Method="dns"; File Method="file")
var ErrProof=errors.New("invalid or unverified ownership proof")

type Scope struct{Origin,Host string}
// ParseScope supports exact HTTPS origins only. DNS verification does not
// automatically grant descendants or other origins. IDNA ASCII is required.
func ParseScope(raw string)(Scope,error){
 n,e:=registry.Normalize(raw);if e!=nil{return Scope{},ErrProof}
 u,e:=url.Parse(n)
 if e!=nil||u.Scheme!="https"||u.Path!="/"||u.RawQuery!=""||u.ForceQuery||strings.Contains(raw,"#")||net.ParseIP(u.Hostname())!=nil||!strings.Contains(u.Hostname(),"."){return Scope{},ErrProof}
 return Scope{u.Scheme+"://"+u.Host,u.Hostname()},nil
}
type Challenge struct{
 Scope Scope
 Method Method
 Digest [32]byte
 ExpiresAt time.Time
}
func NewChallenge(scope Scope,method Method,now time.Time)(Challenge,string,error){
 parsed,e:=ParseScope(scope.Origin)
 if e!=nil||parsed!=scope||(method!=DNS&&method!=File)||now.IsZero(){return Challenge{},"",ErrProof}
 var b [32]byte;if _,e=rand.Read(b[:]);e!=nil{return Challenge{},"",e}
 text:=Prefix+base64.RawURLEncoding.EncodeToString(b[:])
 return Challenge{scope,method,sha256.Sum256([]byte(text)),now.Add(Lifetime)},text,nil
}
func(c Challenge) valid(now time.Time,method Method)bool{
 s,e:=ParseScope(c.Scope.Origin)
 return e==nil&&s==c.Scope&&c.Method==method&&now.Before(c.ExpiresAt)&&!now.IsZero()&&c.Digest!=[32]byte{}
}
func(c Challenge) match(value string)bool{
 if len(value)!=len(Prefix)+43||!strings.HasPrefix(value,Prefix){return false}
 sum:=sha256.Sum256([]byte(value))
 return subtle.ConstantTimeCompare(sum[:],c.Digest[:])==1
}
type TXTResolver interface{LookupTXT(context.Context,string)([]string,error)}
func(c Challenge) VerifyDNS(ctx context.Context,r TXTResolver)error{
 if r==nil||!c.valid(time.Now(),DNS){return ErrProof}
 ctx,cancel:=context.WithTimeout(ctx,5*time.Second);defer cancel()
 records,e:=r.LookupTXT(ctx,"_oly-verify."+c.Scope.Host)
 if e!=nil||ctx.Err()!=nil||len(records)>64||!c.valid(time.Now(),DNS){return ErrProof}
 for _,record:=range records{if c.match(record){return nil}}
 return ErrProof
}
// FileGetter must use Safe Fetch with a gate restricted to the exact proof
// URL, no redirects and independent egress protection. No arbitrary user URL.
type FileGetter interface{GetProof(context.Context,string)(finalURL string,status int,body []byte,err error)}
func(c Challenge) VerifyFile(ctx context.Context,g FileGetter)error{
 if g==nil||!c.valid(time.Now(),File){return ErrProof}
 target:=c.Scope.Origin+FilePath
 ctx,cancel:=context.WithTimeout(ctx,10*time.Second);defer cancel()
 final,status,body,e:=g.GetProof(ctx,target)
 if e!=nil||ctx.Err()!=nil||final!=target||status!=200||len(body)>256||!c.valid(time.Now(),File){return ErrProof}
 if !c.match(strings.TrimSpace(string(body))){return ErrProof};return nil
}
