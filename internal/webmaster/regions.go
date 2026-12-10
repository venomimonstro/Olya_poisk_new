package webmaster
import("context";"github.com/venomimonstro/Olya_poisk_new/internal/identity";"github.com/venomimonstro/Olya_poisk_new/internal/search")
func(s Store)PropertyRegions(ctx context.Context,session,project string)(map[string]string,error){
 d,e:=identity.SessionDigest(session);if e!=nil||s.DB==nil||!uuidPattern.MatchString(project){return nil,ErrProof}
 rows,e:=s.DB.QueryContext(ctx,"SELECT property_id::text,region FROM workspace.list_property_regions($1,$2::uuid)",d[:],project);if e!=nil{return nil,e};defer rows.Close()
 out:=map[string]string{};for rows.Next(){var id,v string;if e=rows.Scan(&id,&v);e!=nil{return nil,e};out[id]=v};return out,rows.Err()
}
func(s Store)SetPropertyRegion(ctx context.Context,session,project,property,region string)error{
 d,e:=identity.SessionDigest(session);if e!=nil||s.DB==nil||!uuidPattern.MatchString(project)||!uuidPattern.MatchString(property)||!search.ValidRegion(region){return ErrProof}
 _,e=s.DB.ExecContext(ctx,"SELECT workspace.set_property_region($1,$2::uuid,$3::uuid,$4)",d[:],project,property,region);return e
}
