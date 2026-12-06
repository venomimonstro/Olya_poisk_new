// Package business implements source-scoped organization data. Only reviewed,
// lawfully reusable public business records belong in this registry.
package business

import (
 "bufio"
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "io"
 "math"
 "net/url"
 "regexp"
 "strings"
 "time"
 "unicode"
 "unicode/utf8"

 "github.com/venomimonstro/Olya_poisk_new/internal/registry"
)

const MaxRows=500
const MaxImportBytes=4<<20
var identifier=regexp.MustCompile(`^[a-zA-Z0-9._-]{1,80}$`)
var slug=regexp.MustCompile(`^[a-z0-9_-]{1,64}$`)
var ErrInvalid=errors.New("invalid business record")
type Row struct{
 Organization string `json:"organization_id"`
 Branch string `json:"branch_id"`
 Name string `json:"name"`
 Website string `json:"website"`
 Category string `json:"category"`
 CMS string `json:"cms"`
 Region string `json:"region"`
 Address string `json:"address"`
 Latitude *float64 `json:"latitude"`
 Longitude *float64 `json:"longitude"`
 ObservedAt time.Time `json:"observed_at"`
}
func textOK(s string,max int,required bool)bool{
 return utf8.ValidString(s)&&len(s)<=max&&(!required||strings.TrimSpace(s)!="")&&strings.IndexFunc(s,unicode.IsControl)<0
}
func validate(r Row,now time.Time)(string,error){
 if !identifier.MatchString(r.Organization)||!identifier.MatchString(r.Branch)||!textOK(r.Name,320,true)||!textOK(r.Address,512,false)||!slug.MatchString(r.Category)||!slug.MatchString(r.Region)||r.CMS!=""&&!slug.MatchString(r.CMS)||r.ObservedAt.IsZero()||r.ObservedAt.After(now){return "",ErrInvalid}
 if (r.Latitude==nil)!=(r.Longitude==nil){return "",ErrInvalid}
 if r.Latitude!=nil{
  a,b:=*r.Latitude,*r.Longitude
  if math.IsNaN(a)||math.IsNaN(b)||math.IsInf(a,0)||math.IsInf(b,0)||a< -90||a>90||b< -180||b>180{return "",ErrInvalid}
 }
 if r.Website==""{return "",nil}
 n,e:=registry.Normalize(r.Website);if e!=nil||n!=r.Website{return "",ErrInvalid}
 u,e:=url.Parse(n);if e!=nil||u.RawQuery!=""||u.ForceQuery{return "",ErrInvalid}
 return u.Hostname(),nil
}
// ParseJSONL validates the complete bounded batch before any DB write.
func ParseJSONL(in io.Reader,now time.Time)([]Row,error){
 lr:=&io.LimitedReader{R:in,N:MaxImportBytes+1}
 sc:=bufio.NewScanner(lr);sc.Buffer(make([]byte,8192),16384)
 rows:=make([]Row,0,MaxRows);branches:=map[string]bool{}
 for sc.Scan(){
  if len(rows)>=MaxRows||lr.N<=0{return nil,ErrInvalid}
  d:=json.NewDecoder(strings.NewReader(sc.Text()));d.DisallowUnknownFields()
  var r Row;var extra any
  if d.Decode(&r)!=nil||d.Decode(&extra)!=io.EOF{return nil,ErrInvalid}
  if _,e:=validate(r,now);e!=nil||branches[r.Branch]{return nil,ErrInvalid}
  branches[r.Branch]=true;rows=append(rows,r)
 }
 if e:=sc.Err();e!=nil{return nil,e}
 if lr.N<=0||len(rows)==0{return nil,ErrInvalid};return rows,nil
}

type Importer struct{DB *sql.DB}
// Import atomically upserts a reviewed source batch. Older observations cannot
// overwrite newer data. Revoked source approval never changes here.
func(i Importer) Import(ctx context.Context,source int64,rows []Row)error{
 if i.DB==nil||source<=0||len(rows)<1||len(rows)>MaxRows{return ErrInvalid}
 now:=time.Now();hosts:=make([]string,len(rows));seen:=map[string]bool{}
 for n,r:=range rows{h,e:=validate(r,now);if e!=nil||seen[r.Branch]{return ErrInvalid};hosts[n]=h;seen[r.Branch]=true}
 tx,e:=i.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return e};defer tx.Rollback()
 var approved bool
 e=tx.QueryRowContext(ctx,"SELECT approved AND approved_until>clock_timestamp() FROM business.sources WHERE id=$1 FOR UPDATE",source).Scan(&approved)
 if e!=nil{return e};if !approved{return ErrInvalid}
 for n,r:=range rows{
  var org int64
  e=tx.QueryRowContext(ctx,`INSERT INTO business.organizations(source_id,external_id,name,website,host,category,cms,observed_at)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8)
 ON CONFLICT(source_id,external_id) DO UPDATE SET name=excluded.name,website=excluded.website,host=excluded.host,category=excluded.category,cms=excluded.cms,observed_at=excluded.observed_at
 WHERE business.organizations.observed_at<excluded.observed_at AND business.organizations.active RETURNING id`,source,r.Organization,r.Name,r.Website,hosts[n],r.Category,r.CMS,r.ObservedAt).Scan(&org)
  if errors.Is(e,sql.ErrNoRows){e=tx.QueryRowContext(ctx,"SELECT id FROM business.organizations WHERE source_id=$1 AND external_id=$2 AND active",source,r.Organization).Scan(&org)}
  if e!=nil{return e}
  // A branch cannot silently move to a different organization.
  var branch int64
  e=tx.QueryRowContext(ctx,`INSERT INTO business.branches(organization_id,source_id,external_id,region,address,latitude,longitude,observed_at)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8)
 ON CONFLICT(source_id,external_id) DO UPDATE SET region=excluded.region,address=excluded.address,latitude=excluded.latitude,longitude=excluded.longitude,observed_at=excluded.observed_at
 WHERE business.branches.organization_id=excluded.organization_id AND business.branches.observed_at<excluded.observed_at AND business.branches.active RETURNING id`,org,source,r.Branch,r.Region,r.Address,r.Latitude,r.Longitude,r.ObservedAt).Scan(&branch)
  if errors.Is(e,sql.ErrNoRows){e=tx.QueryRowContext(ctx,"SELECT id FROM business.branches WHERE source_id=$1 AND external_id=$2 AND organization_id=$3 AND active",source,r.Branch,org).Scan(&branch)}
  if e!=nil{return e}
 }
 // Ensure source did not expire while writing.
 if e=tx.QueryRowContext(ctx,"SELECT approved AND approved_until>clock_timestamp() FROM business.sources WHERE id=$1",source).Scan(&approved);e!=nil{return e}
 if !approved{return ErrInvalid};return tx.Commit()
}
