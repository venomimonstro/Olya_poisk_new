package commercial

import (
 "context"
 "database/sql"
 "errors"
)

type Grant struct{Project,Product,Origin string}
type Access struct{DB *sql.DB}

// Reserve charges an authorized attempt before expensive work. No automatic
// refunds on failure. Confirm rechecks current authorization before output.
func(a Access) Reserve(ctx context.Context,key Key,product string)(Grant,error){return a.check(ctx,key,product,true)}
func(a Access) Confirm(ctx context.Context,key Key,product string,expected Grant)error{
 g,e:=a.check(ctx,key,product,false);if e!=nil{return e}
 if g!=expected{return ErrDenied};return nil
}
func(a Access) check(ctx context.Context,key Key,product string,charge bool)(Grant,error){
 var g Grant
 if a.DB==nil||!idPattern.MatchString(key.ID)||key.Digest==[32]byte{}||product!="site_search"&&product!="business_search"{return g,ErrDenied}
 var state string;var project sql.NullString
 e:=a.DB.QueryRowContext(ctx,"SELECT status,project_id::text,origin FROM commercial.authorize($1,$2,$3,$4)",key.ID,key.Digest[:],product,charge).Scan(&state,&project,&g.Origin)
 if e!=nil{return Grant{},e}
 switch state{
 case "denied":return Grant{},ErrDenied
 case "quota":return Grant{},ErrQuota
 case "ok":
  if !project.Valid||project.String==""||product=="site_search"&&g.Origin==""||product=="business_search"&&g.Origin!=""{return Grant{},errors.New("invalid authorization result")}
  g.Project=project.String;g.Product=product;return g,nil
 default:return Grant{},errors.New("invalid authorization result")
 }
}
