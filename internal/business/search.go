package business

import (
 "context"
 "database/sql"
 "errors"
 "strings"
 "unicode"
 "unicode/utf8"
)

type Filter struct{Query,Category,CMS,Region,Host string;After int64;Limit int}
type Result struct{
 ID,OrganizationID int64
 Name,Website,Category,CMS,Region,Address,Source string
 ObservedAt string
 Latitude,Longitude *float64
}
type Searcher struct{DB *sql.DB}
func (f Filter) Valid()bool{
 if f.After<0||f.Limit<1||f.Limit>50||len(f.Query)>256||!utf8.ValidString(f.Query)||strings.IndexFunc(f.Query,unicode.IsControl)>=0{return false}
 for _,v:=range []string{f.Category,f.CMS,f.Region}{if v!=""&&!slug.MatchString(v){return false}}
 if len(f.Host)>253||f.Host!=strings.ToLower(f.Host){return false}
 for _,c:=range f.Host{if !(c>='a'&&c<='z'||c>='0'&&c<='9'||c=='-'||c=='.'){return false}}
 return strings.TrimSpace(f.Query)!=""||f.Category!=""||f.CMS!=""||f.Region!=""||f.Host!=""
}
// Search returns bounded branch records from currently approved sources. It
// does not query raw crawler bodies or expose owner/account data.
func(s Searcher) Search(ctx context.Context,f Filter)([]Result,error){
 if !f.Valid(){return nil,ErrInvalid};if s.DB==nil{return nil,errors.New("business search unavailable")}
 rows,e:=s.DB.QueryContext(ctx,`SELECT b.id,o.id,o.name,o.website,o.category,o.cms,b.region,b.address,src.label,
 to_char(least(b.observed_at,o.observed_at) AT TIME ZONE 'UTC','YYYY-MM-DD'),b.latitude,b.longitude
 FROM business.branches b JOIN business.organizations o ON o.id=b.organization_id AND o.source_id=b.source_id
 JOIN business.sources src ON src.id=b.source_id
 WHERE src.approved AND src.approved_until>clock_timestamp() AND o.active AND b.active AND b.id>$1
 AND ($2='' OR o.search_vector @@ plainto_tsquery('russian'::regconfig,$2))
 AND ($3='' OR o.category=$3) AND ($4='' OR o.cms=$4) AND ($5='' OR b.region=$5) AND ($6='' OR o.host=$6)
 ORDER BY b.id LIMIT $7`,f.After,strings.TrimSpace(f.Query),f.Category,f.CMS,f.Region,f.Host,f.Limit)
 if e!=nil{return nil,e};defer rows.Close()
 out:=make([]Result,0,f.Limit)
 for rows.Next(){var r Result;if e=rows.Scan(&r.ID,&r.OrganizationID,&r.Name,&r.Website,&r.Category,&r.CMS,&r.Region,&r.Address,&r.Source,&r.ObservedAt,&r.Latitude,&r.Longitude);e!=nil{return nil,e};out=append(out,r)}
 if e=rows.Err();e!=nil{return nil,e};return out,nil
}
