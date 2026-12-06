package webmaster

import (
 "context"
 "database/sql"
 "errors"
 "regexp"
 "strings"
 "time"
 "unicode"
 "unicode/utf8"

 "github.com/venomimonstro/Olya_poisk_new/internal/identity"
)

var uuidPattern=regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)
type Project struct{ID,Name,Role string}
type Property struct{ID,Origin string;Verified bool;ExpiresAt *time.Time}
type Issued struct{PropertyID,ChallengeID,Origin,Token string;Method Method}
type Store struct{DB *sql.DB}
func (s Store) Projects(ctx context.Context,session string)([]Project,error){
 digest,e:=identity.SessionDigest(session);if e!=nil||s.DB==nil{return nil,ErrProof}
 rows,e:=s.DB.QueryContext(ctx,"SELECT project_id::text,name,role FROM workspace.list_projects($1)",digest[:])
 if e!=nil{return nil,e};defer rows.Close()
 out:=make([]Project,0)
 for rows.Next(){var p Project;if e=rows.Scan(&p.ID,&p.Name,&p.Role);e!=nil{return nil,e};out=append(out,p)}
 return out,rows.Err()
}
func (s Store) CreateProject(ctx context.Context,session,name string)(string,error){
 digest,e:=identity.SessionDigest(session)
 name=strings.TrimSpace(name)
 if e!=nil||s.DB==nil||!utf8.ValidString(name)||utf8.RuneCountInString(name)<1||utf8.RuneCountInString(name)>160||strings.IndexFunc(name,unicode.IsControl)>=0{return "",ErrProof}
 id,e:=identity.RandomUUID();if e!=nil{return "",e}
 var created string
 e=s.DB.QueryRowContext(ctx,"SELECT workspace.create_project($1,$2::uuid,$3)::text",digest[:],id,name).Scan(&created);return created,e
}
func (s Store) Properties(ctx context.Context,session,project string)([]Property,error){
 digest,e:=identity.SessionDigest(session);if e!=nil||s.DB==nil||!uuidPattern.MatchString(project){return nil,ErrProof}
 rows,e:=s.DB.QueryContext(ctx,"SELECT property_id::text,origin,verified,expires_at FROM workspace.list_properties($1,$2::uuid)",digest[:],project)
 if e!=nil{return nil,e};defer rows.Close()
 out:=make([]Property,0)
 for rows.Next(){var p Property;if e=rows.Scan(&p.ID,&p.Origin,&p.Verified,&p.ExpiresAt);e!=nil{return nil,e};out=append(out,p)}
 return out,rows.Err()
}
func(s Store) Issue(ctx context.Context,session,project,raw string,method Method)(Issued,error){
 digest,e:=identity.SessionDigest(session);if e!=nil||s.DB==nil||!uuidPattern.MatchString(project){return Issued{},ErrProof}
 scope,e:=ParseScope(raw);if e!=nil{return Issued{},e}
 challenge,token,e:=NewChallenge(scope,method,time.Now());if e!=nil{return Issued{},e}
 propertyID,e:=identity.RandomUUID();if e!=nil{return Issued{},e}
 challengeID,e:=identity.RandomUUID();if e!=nil{return Issued{},e}
 var actual string
 e=s.DB.QueryRowContext(ctx,"SELECT workspace.issue_property_challenge($1,$2::uuid,$3::uuid,$4::uuid,$5,$6,$7)::text",digest[:],project,propertyID,challengeID,scope.Origin,string(method),challenge.Digest[:]).Scan(&actual)
 if e!=nil{return Issued{},e}
 return Issued{actual,challengeID,scope.Origin,token,method},nil
}

// Verify loads the session-bound challenge from PostgreSQL, performs the
// trusted network proof outside any DB transaction, then atomically consumes
// that exact still-current challenge. No client-supplied success flag.
func(s Store) Verify(ctx context.Context,session,expectedProject,id string,dns TXTResolver,file FileGetter)(string,error){
 digest,e:=identity.SessionDigest(session);if e!=nil||s.DB==nil||!uuidPattern.MatchString(expectedProject)||!uuidPattern.MatchString(id){return "",ErrProof}
 var project,property,origin,method string;var proof []byte;var expires time.Time
 e=s.DB.QueryRowContext(ctx,"SELECT project_id::text,property_id::text,origin,method,digest,expires_at FROM workspace.load_property_challenge($1,$2::uuid,$3::uuid)",digest[:],expectedProject,id).Scan(&project,&property,&origin,&method,&proof,&expires)
 if errors.Is(e,sql.ErrNoRows){return "",ErrProof};if e!=nil{return "",e}
 scope,e:=ParseScope(origin);if e!=nil||scope.Origin!=origin||project!=expectedProject||len(proof)!=32{return "",ErrProof}
 c:=Challenge{Scope:scope,Method:Method(method),ExpiresAt:expires};copy(c.Digest[:],proof)
 switch c.Method{case DNS:e=c.VerifyDNS(ctx,dns);case File:e=c.VerifyFile(ctx,file);default:return "",ErrProof}
 if e!=nil{return "",e}
 var confirmed string
 e=s.DB.QueryRowContext(ctx,"SELECT workspace.confirm_property_challenge($1,$2::uuid,$3)::text",digest[:],id,proof).Scan(&confirmed)
 if e!=nil{return "",e};if confirmed!=property{return "",ErrProof};return confirmed,nil
}
