// Package document prepares bounded, already extracted text for durable storage.
// It deliberately does not parse untrusted HTML or decide publication policy.
package document
import(
 "crypto/sha256"
 "encoding/binary"
 "errors"
 "math/bits"
 "regexp"
 "strings"
 "strconv"
 "unicode"
 "unicode/utf8"
)
const MaxBody=128<<10
type Input struct{
 HeadingStructure HeadingProfile
 Title,Description,Body string
 // SnippetHint is a real extracted paragraph, not a synthetic description.
 SnippetHint string
 // EntityKey is populated only from validated structured observations.
 // A different nonempty key prevents near-duplicate suppression.
 EntityKey string
 // CanonicalHash is a same-origin normalized URL hint, never a policy decision.
 CanonicalHash string
 Headings,CMS string
 CMSConfidence int
 SchemaTypes int
 Facts Facts
}
type Prepared struct{
 HeadingProfile string
 Title,Description,Body,EntityKey,Snippet string
 CanonicalHash string
 Headings,CMS string
 CMSConfidence int
 SchemaTypes int
 FactsJSON string
 ContentHash [32]byte
 RevisionHash [32]byte
 SimHash uint64
 TokenCount int
 Profile ContentProfile
}
var canonicalDigest=regexp.MustCompile("^[0-9a-f]{64}$")
var templateExpr=regexp.MustCompile(`\{\{[^{}]{0,256}\}\}`)
func clean(s string,limit int)(string,error){
 if !utf8.ValidString(s)||len(s)>limit{return "",errors.New("invalid text or size")}
 if strings.Contains(s,"{{"){s=templateExpr.ReplaceAllString(s," ")}
 var b strings.Builder
 b.Grow(len(s))
 gap:=false
 for _,r:=range s{
  if unicode.IsSpace(r)||unicode.IsControl(r){gap=b.Len()>0;continue}
  if gap{b.WriteByte(' ');gap=false}
  b.WriteRune(r)
 }
 return b.String(),nil
}
func Prepare(in Input)(Prepared,error){
 var p Prepared;var e error
 if p.Title,e=clean(in.Title,8192);e!=nil{return p,e}
 if p.Description,e=clean(in.Description,8192);e!=nil{return p,e}
 if p.Body,e=clean(in.Body,MaxBody);e!=nil{return p,e}
 if p.EntityKey,e=clean(in.EntityKey,512);e!=nil{return p,e}
 if in.CanonicalHash!=""&&!canonicalDigest.MatchString(in.CanonicalHash){return p,errors.New("invalid canonical digest")};p.CanonicalHash=in.CanonicalHash
 if p.Headings,e=clean(in.Headings,MaxHeadings);e!=nil{return p,e}
 if !ValidCMS(in.CMS,in.CMSConfidence){return p,errors.New("invalid CMS evidence")}
 p.CMS,p.CMSConfidence=in.CMS,in.CMSConfidence
 if in.SchemaTypes<0||in.SchemaTypes & ^SchemaMask!=0{return p,errors.New("invalid schema evidence")}
 if in.SchemaTypes!=0&&p.EntityKey!=""&&(in.SchemaTypes&SchemaProduct==0||!structuredProductKey.MatchString(p.EntityKey)){return p,errors.New("invalid product evidence")}
 p.SchemaTypes=in.SchemaTypes
 if p.FactsJSON,e=in.Facts.encode(p.SchemaTypes);e!=nil{return p,e}
 if p.HeadingProfile,e=in.HeadingStructure.Encode();e!=nil{return p,e}
 if p.Body==""{return p,errors.New("empty document body")}
 hint,e:=clean(in.SnippetHint,2048);if e!=nil{return p,e}
 if !strings.Contains(p.Body,hint){hint=""}
 p.ContentHash=sha256.Sum256([]byte(p.Body))
 h:=sha256.New()
 fields:=[]string{p.Title,p.Description,p.Body,p.EntityKey,"aionet-content-profile-v1","aionet-text-presentation-v3",hint}
 if p.Headings!=""||p.CMS!=""{fields=append(fields,"aionet-signals-v1",p.Headings,p.CMS,string(rune('0'+p.CMSConfidence)))}
 if p.SchemaTypes!=0{fields=append(fields,"aionet-schema-v1",strconv.Itoa(p.SchemaTypes))}
 if p.HeadingProfile!=""{fields=append(fields,"aionet-heading-profile-v1",p.HeadingProfile)}
 if p.CanonicalHash!=""{fields=append(fields,"aionet-canonical-v1",p.CanonicalHash)}
 if p.FactsJSON!="{}"{fields=append(fields,"aionet-facts-v1",p.FactsJSON)}
 for _,s:=range fields{
  var n [8]byte;binary.BigEndian.PutUint64(n[:],uint64(len(s)));h.Write(n[:]);h.Write([]byte(s))
 }
 copy(p.RevisionHash[:],h.Sum(nil))
 p.Snippet=p.Body
 if len([]rune(hint))>=45{p.Snippet=hint}
 if len([]rune(p.Description))>=30&&p.Description!=p.Title{p.Snippet=p.Description}
 if len(p.Snippet)>2048{
  n:=2048;for !utf8.RuneStart(p.Snippet[n]){n--};p.Snippet=p.Snippet[:n]
 }
 words:=strings.FieldsFunc(strings.ToLower(p.Body),func(r rune)bool{return !unicode.IsLetter(r)&&!unicode.IsDigit(r)})
 p.TokenCount=len(words)
 // Unique term contribution avoids repeated-keyword domination.
 seen:=map[string]bool{};var weights [64]int
 for _,w:=range words{
  if len(w)>256||seen[w]{continue};seen[w]=true
  sum:=sha256.Sum256([]byte(w));v:=binary.BigEndian.Uint64(sum[:8])
  for i:=0;i<64;i++{if v&(uint64(1)<<i)!=0{weights[i]++}else{weights[i]--}}
 }
 for i,w:=range weights{if w>0{p.SimHash|=uint64(1)<<i}}
 p.Profile=classify(p,words,len(seen))
 return p,nil
}
// NearCandidate is a review signal only; it cannot merge documents or policies.
func NearCandidate(a,b Prepared)bool{
 if a.TokenCount<20||b.TokenCount<20{return false}
 if a.EntityKey!=b.EntityKey&&(a.EntityKey!=""||b.EntityKey!=""){return false}
 if a.ContentHash==b.ContentHash{return true}
 return bits.OnesCount64(a.SimHash^b.SimHash)<=3
}
