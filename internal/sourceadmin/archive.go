package sourceadmin

import (
 "bufio"
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "io"
 "regexp"
 "strconv"
 "strings"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/discovery"
 "github.com/venomimonstro/Olya_poisk_new/internal/registry"
)

var archiveName=regexp.MustCompile(`^crawl-data/CC-MAIN-[0-9]{4}-[0-9]{2}/segments/[0-9]+[.][0-9]+/warc/[A-Za-z0-9._-]+[.]warc[.]gz$`)
var archiveDigest=regexp.MustCompile(`^[A-Z2-7]{32}$`)
var archivePath=regexp.MustCompile(`^/[A-Za-z0-9._~/-]*$`)
var archiveExcluded=regexp.MustCompile(`(?i)(/[.]|[.](jpg|jpeg|png|gif|webp|svg|ico|css|js|zip|gz|tar|pdf|mp4|mp3|woff|woff2|xml|exe|json|txt|php[0-9]+|sql|bak|env|log)/?$)`)
var archiveSHA=regexp.MustCompile(`^[a-f0-9]{64}$`)
type Capture struct{
 URL string `json:"url"`
 Timestamp string `json:"timestamp"`
 Filename string `json:"filename"`
 Offset string `json:"offset"`
 Length string `json:"length"`
 Digest string `json:"digest"`
}
type cdxRow struct{
 Capture
 Status string `json:"status"`
 MIME string `json:"mime"`
 Detected string `json:"mime-detected"`
}
type ArchivePlan struct{
 Scope string `json:"scope"`
 SHA256 string `json:"sha256"`
 Read int `json:"read"`
 Skipped int `json:"skipped"`
 Captures []Capture `json:"captures"`
}
// ParseCDX accepts a reviewed local CDX JSONL response, not WARC data.
// Only fresh, exact-origin HTML URL hints survive. Newest duplicate wins.
func ParseCDX(rd io.Reader,scope string,now time.Time)(ArchivePlan,error){
 out:=ArchivePlan{Scope:scope,Captures:[]Capture{}}
 n,e:=NormalizeOrigin(scope);if rd==nil||e!=nil||n!=scope||now.IsZero(){return out,ErrInvalid}
 lr:=&io.LimitedReader{R:rd,N:(1<<20)+1};hash:=sha256.New()
 sc:=bufio.NewScanner(io.TeeReader(lr,hash));sc.Buffer(make([]byte,4096),16384)
 seen:=map[string]int{}
 for sc.Scan(){
  out.Read++;if out.Read>1000||lr.N<=0{return ArchivePlan{},ErrInvalid}
  var row cdxRow
  if json.Unmarshal(sc.Bytes(),&row)!=nil||row.URL==""{return ArchivePlan{},ErrInvalid}
  at,e:=time.Parse("20060102150405",row.Timestamp)
  offset,oe:=strconv.ParseInt(row.Offset,10,64);length,le:=strconv.ParseInt(row.Length,10,64)
  n,ne:=registry.Normalize(row.URL)
  path:=strings.TrimPrefix(row.URL,scope)
  if e!=nil||at.After(now)||now.Sub(at)>90*24*time.Hour||row.Status!="200"||(row.MIME!="text/html"&&row.MIME!="application/xhtml+xml")||row.Detected!=""&&row.Detected!="text/html"&&row.Detected!="application/xhtml+xml"||
   !archiveName.MatchString(row.Filename)||len(row.Filename)>512||!archiveDigest.MatchString(row.Digest)||oe!=nil||le!=nil||offset<0||length<1||length>16<<20||offset>1<<40||
   ne!=nil||n!=row.URL||!strings.HasPrefix(row.URL,scope+"/")||len(row.URL)>1024||len(path)>512||!archivePath.MatchString(path)||archiveExcluded.MatchString(path)||discovery.PageCandidate(scope+"/__aionet_archive_probe__",row.URL)!=row.URL{
   out.Skipped++;continue
  }
  if i,ok:=seen[row.URL];ok{out.Skipped++;if row.Timestamp>out.Captures[i].Timestamp{out.Captures[i]=row.Capture};continue}
  if len(out.Captures)>=20{return ArchivePlan{},ErrInvalid}
  seen[row.URL]=len(out.Captures);out.Captures=append(out.Captures,row.Capture)
 }
 if sc.Err()!=nil||lr.N<=0||out.Read==0||len(out.Captures)==0{return ArchivePlan{},ErrInvalid}
 out.SHA256=hex.EncodeToString(hash.Sum(nil));return out,nil
}
type ArchiveResult struct{Queued int `json:"queued"`;Known int `json:"known"`}
func(s Store) ImportArchive(ctx context.Context,id,version int64,plan ArchivePlan,reason string)(ArchiveResult,error){
 var out ArchiveResult
 if s.DB==nil||id<1||version<1||len(plan.Captures)<1||len(plan.Captures)>20||!archiveSHA.MatchString(plan.SHA256)||!validReason(reason){return out,ErrInvalid}
 raw,e:=json.Marshal(plan.Captures);if e!=nil{return out,e}
 var result []byte
 e=s.DB.QueryRowContext(ctx,"SELECT crawl.import_archive($1,$2,$3,$4,$5::jsonb,$6)",id,version,plan.Scope,plan.SHA256,string(raw),strings.TrimSpace(reason)).Scan(&result)
 if e!=nil{return out,e};if len(result)>1024||json.Unmarshal(result,&out)!=nil||out.Queued<0||out.Known<0||out.Queued+out.Known!=len(plan.Captures){return ArchiveResult{},ErrInvalid}
 return out,nil
}

func(s Store) WithdrawArchive(ctx context.Context,id,version int64,digest,reason string)(int,error){
 if s.DB==nil||id<1||version<1||!archiveSHA.MatchString(digest)||!validReason(reason){return 0,ErrInvalid}
 var n int;e:=s.DB.QueryRowContext(ctx,"SELECT crawl.withdraw_archive($1,$2,$3,$4)",id,version,digest,strings.TrimSpace(reason)).Scan(&n)
 if e!=nil||n<0||n>20{return 0,ErrInvalid};return n,nil
}
