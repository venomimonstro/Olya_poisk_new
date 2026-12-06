package webmaster

import (
 "context"
 "regexp"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/commercial"
 "github.com/venomimonstro/Olya_poisk_new/internal/identity"
)
var apiID=regexp.MustCompile(`^[a-f0-9]{16}$`)
type Plan struct{Product string;Active bool;Until time.Time;Limit,Used int}
type APIKey struct{ID,Product,Origin string;ExpiresAt time.Time;Active bool}
type APISettings struct{Plans []Plan;Keys []APIKey}
func(s Store) APISettings(ctx context.Context,session,project string)(APISettings,error){
 var out APISettings
 d,e:=identity.SessionDigest(session);if e!=nil||s.DB==nil||!uuidPattern.MatchString(project){return out,ErrProof}
 plans,e:=s.DB.QueryContext(ctx,"SELECT * FROM workspace.api_plans($1,$2::uuid)",d[:],project);if e!=nil{return out,e}
 for plans.Next(){var p Plan;if e=plans.Scan(&p.Product,&p.Active,&p.Until,&p.Limit,&p.Used);e!=nil{plans.Close();return APISettings{},e};out.Plans=append(out.Plans,p)}
 e=plans.Err();plans.Close();if e!=nil{return APISettings{},e}
 keys,e:=s.DB.QueryContext(ctx,"SELECT * FROM workspace.api_keys($1,$2::uuid)",d[:],project);if e!=nil{return APISettings{},e};defer keys.Close()
 for keys.Next(){var k APIKey;if e=keys.Scan(&k.ID,&k.Product,&k.Origin,&k.ExpiresAt,&k.Active);e!=nil{return APISettings{},e};out.Keys=append(out.Keys,k)}
 if e=keys.Err();e!=nil{return APISettings{},e};return out,nil
}
func(s Store) IssueAPIKey(ctx context.Context,session,project,product,property string)(string,error){
 d,e:=identity.SessionDigest(session)
 if e!=nil||s.DB==nil||!uuidPattern.MatchString(project)||product!="site_search"&&product!="business_search"{return "",ErrProof}
 if product=="site_search"&&!uuidPattern.MatchString(property)||product=="business_search"&&property!=""{return "",ErrProof}
 k,token,e:=commercial.Generate();if e!=nil{return "",e}
 var p any
 if property!=""{p=property}
 var actual string
 e=s.DB.QueryRowContext(ctx,"SELECT workspace.issue_api_key($1,$2::uuid,$3,$4::uuid,$5,$6)",d[:],project,product,p,k.ID,k.Digest[:]).Scan(&actual)
 if e!=nil{return "",e};if actual!=k.ID{return "",ErrProof};return token,nil
}
func(s Store) RevokeAPIKey(ctx context.Context,session,project,id string)error{
 d,e:=identity.SessionDigest(session);if e!=nil||s.DB==nil||!uuidPattern.MatchString(project)||!apiID.MatchString(id){return ErrProof}
 _,e=s.DB.ExecContext(ctx,"SELECT workspace.revoke_api_key($1,$2::uuid,$3)",d[:],project,id);return e
}
