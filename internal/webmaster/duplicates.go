package webmaster

import (
 "context"
 "net/url"
 "strings"

 "github.com/venomimonstro/Olya_poisk_new/internal/identity"
 "github.com/venomimonstro/Olya_poisk_new/internal/registry"
)

const MaxDuplicateRows = 50

type Duplicate struct {
 URL string
 SameTitle, SameDescription, SameBody, NearBody bool
}
type DuplicateReport struct {
 URL string
 Matches []Duplicate
 More bool
}

// Duplicates compares exact stored metadata and normalized body hashes.
// Results cover a bounded sample, not every live page of a site.
func(s Store) Duplicates(ctx context.Context,session,project,property,raw string)(DuplicateReport,error){
 digest,e:=identity.SessionDigest(session)
 if e!=nil||s.DB==nil||!uuidPattern.MatchString(project)||!uuidPattern.MatchString(property){return DuplicateReport{},ErrProof}
 n,e:=normalizePageURL(raw);if e!=nil{return DuplicateReport{},e}
 u,e:=url.Parse(n);if e!=nil{return DuplicateReport{},ErrProof}
 prefix:=u.Scheme+"://"+u.Host+"/"
 rows,e:=s.DB.QueryContext(ctx,"SELECT url,same_title,same_description,same_body,near_body FROM workspace.seo_duplicates_v2($1,$2::uuid,$3::uuid,$4)",digest[:],project,property,n)
 if e!=nil{return DuplicateReport{},e};defer rows.Close()
 out:=DuplicateReport{URL:n,Matches:make([]Duplicate,0,MaxDuplicateRows)}
 seen:=map[string]bool{}
 for rows.Next(){
  var d Duplicate
  if e=rows.Scan(&d.URL,&d.SameTitle,&d.SameDescription,&d.SameBody,&d.NearBody);e!=nil{return DuplicateReport{},e}
  canonical,e:=registry.Normalize(d.URL)
  if e!=nil||canonical!=d.URL||!strings.HasPrefix(d.URL,prefix)||d.URL==n||seen[d.URL]||(!d.SameTitle&&!d.SameDescription&&!d.SameBody&&!d.NearBody)||out.More{return DuplicateReport{},ErrProof}
  seen[d.URL]=true
  if len(out.Matches)==MaxDuplicateRows{out.More=true;continue}
  out.Matches=append(out.Matches,d)
 }
 if e=rows.Err();e!=nil{return DuplicateReport{},e}
 return out,nil
}
