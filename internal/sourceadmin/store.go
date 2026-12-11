package sourceadmin

import (
 "context"
 "database/sql"
 "errors"
 "net"
 "net/url"
 "strings"
 "unicode"
 "unicode/utf8"

 "github.com/venomimonstro/Olya_poisk_new/internal/registry"
)

var ErrInvalid=errors.New("invalid source operation")
type Source struct{
 ID int64
 Origin string
 Allowed,IndexApproved bool
 PolicyVersion int64
 DiscoveryLimit int
}
type Store struct{DB *sql.DB}

func NormalizeOrigin(raw string)(string,error){
 if len(raw)>512||strings.TrimSpace(raw)!=raw{return "",ErrInvalid}
 n,e:=registry.Normalize(raw);if e!=nil{return "",ErrInvalid}
 u,e:=url.Parse(n)
 if e!=nil||u.Path!="/"||u.RawQuery!=""||u.ForceQuery||u.Fragment!=""||u.Port()!=""||net.ParseIP(u.Hostname())!=nil||!strings.Contains(u.Hostname(),"."){return "",ErrInvalid}
 for _,suffix:=range []string{".localhost",".local",".internal",".invalid",".test",".example",".onion",".home.arpa"}{if strings.HasSuffix(u.Hostname(),suffix){return "",ErrInvalid}}
 return u.Scheme+"://"+u.Host,nil
}
func validReason(reason string)bool{
 return utf8.ValidString(reason)&&len(reason)<=1024&&strings.TrimSpace(reason)!=""&&strings.IndexFunc(reason,unicode.IsControl)<0
}
func(s Store) Register(ctx context.Context,origin,reason string)(int64,error){
 n,e:=NormalizeOrigin(origin);if e!=nil||s.DB==nil||!validReason(reason){return 0,ErrInvalid}
 var id int64
 e=s.DB.QueryRowContext(ctx,"SELECT crawl.register_source($1,$2)",n,strings.TrimSpace(reason)).Scan(&id)
 return id,e
}
func(s Store) Policy(ctx context.Context,id,expected int64,approve bool,limit int,reason string)(int64,error){
 if s.DB==nil||id<1||expected<1||limit<1||limit>10000||!validReason(reason){return 0,ErrInvalid}
 var version int64
 e:=s.DB.QueryRowContext(ctx,"SELECT crawl.set_source_policy($1,$2,$3,$4,$5)",id,expected,approve,limit,strings.TrimSpace(reason)).Scan(&version)
 return version,e
}
func(s Store) List(ctx context.Context,after int64,limit int)([]Source,error){
 if s.DB==nil||after<0||limit<1||limit>200{return nil,ErrInvalid}
 rows,e:=s.DB.QueryContext(ctx,"SELECT id,origin,allowed,index_approved,policy_version,discovery_limit FROM crawl.origins WHERE id>$1 ORDER BY id LIMIT $2",after,limit)
 if e!=nil{return nil,e};defer rows.Close()
 out:=make([]Source,0,limit)
 for rows.Next(){var v Source;if e=rows.Scan(&v.ID,&v.Origin,&v.Allowed,&v.IndexApproved,&v.PolicyVersion,&v.DiscoveryLimit);e!=nil{return nil,e};out=append(out,v)}
 return out,rows.Err()
}
