package sourceadmin
import("context";"net/url";"strconv";"strings";"unicode")
type SourceFilterBackend interface{FilterSources(context.Context,int64,int,string,string)([]Source,error)}
func validSourceFilter(q,status string)bool{
 if len(q)>253||(status!=""&&status!="approved"&&status!="blocked"){return false}
 return strings.IndexFunc(q,func(r rune)bool{return !(unicode.IsLetter(r)||unicode.IsDigit(r)||strings.ContainsRune(".-:/_",r))})<0
}
func sourceListURL(after int64,q,status string)string{
 v:=url.Values{};if after>0{v.Set("after",strconv.FormatInt(after,10))};if q!=""{v.Set("q",q)};if status!=""{v.Set("status",status)};if len(v)==0{return "/"};return "/?"+v.Encode()
}
func(s Store) FilterSources(ctx context.Context,after int64,limit int,q,status string)([]Source,error){
 if s.DB==nil||after<0||limit<1||limit>200||!validSourceFilter(q,status){return nil,ErrInvalid}
 rows,e:=s.DB.QueryContext(ctx,"SELECT id,origin,allowed,index_approved,policy_version,discovery_limit FROM crawl.origins WHERE id>$1 AND ($2='' OR strpos(lower(origin),$2)>0) AND ($3='' OR $3='approved' AND allowed AND index_approved OR $3='blocked' AND NOT(allowed AND index_approved)) ORDER BY id LIMIT $4",after,q,status,limit)
 if e!=nil{return nil,e};defer rows.Close();out:=make([]Source,0,limit)
 for rows.Next(){var v Source;if e=rows.Scan(&v.ID,&v.Origin,&v.Allowed,&v.IndexApproved,&v.PolicyVersion,&v.DiscoveryLimit);e!=nil{return nil,e};out=append(out,v)}
 return out,rows.Err()
}
