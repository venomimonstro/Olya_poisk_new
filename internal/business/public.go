package business

import(
 "context"
 "database/sql"
 "errors"
 "strings"
)

const PublicLimit=20
type PublicResult struct{Name,Website,Category,Region,Address,Source,ObservedAt string}
type PublicSearcher struct{DB *sql.DB}
func(s PublicSearcher) Find(ctx context.Context,q,category,region string)([]PublicResult,error){
 q=strings.TrimSpace(q)
 f:=Filter{Query:q,Category:category,Region:region,Limit:PublicLimit}
 if !f.Valid()||q==""&&(category==""||region==""){return nil,ErrInvalid}
 if s.DB==nil{return nil,errors.New("business directory unavailable")}
 rows,e:=s.DB.QueryContext(ctx,`SELECT name,website,category,region,address,source,to_char(observed_at AT TIME ZONE 'UTC','YYYY-MM-DD')
 FROM business.public_branches
 WHERE ($1='' OR search_vector @@ plainto_tsquery('russian'::regconfig,$1))
 AND ($2='' OR category=$2) AND ($3='' OR region=$3)
 ORDER BY id LIMIT 20`,q,category,region)
 if e!=nil{return nil,e};defer rows.Close()
 out:=make([]PublicResult,0,PublicLimit)
 for rows.Next(){var r PublicResult;if e=rows.Scan(&r.Name,&r.Website,&r.Category,&r.Region,&r.Address,&r.Source,&r.ObservedAt);e!=nil{return nil,e};out=append(out,r)}
 return out,rows.Err()
}
