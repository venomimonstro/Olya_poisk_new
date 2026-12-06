package webmaster

import (
 "context"
 "github.com/venomimonstro/Olya_poisk_new/internal/identity"
)
type Member struct{ID,Email,Role string}
func validTeamRole(role string)bool{
 switch role{case "seo","analyst","developer","finance","viewer":return true};return false
}
func(s Store) Team(ctx context.Context,session,project string)([]Member,error){
 d,e:=identity.SessionDigest(session);if e!=nil||s.DB==nil||!uuidPattern.MatchString(project){return nil,ErrProof}
 rows,e:=s.DB.QueryContext(ctx,"SELECT account_id::text,email,role FROM workspace.list_team($1,$2::uuid)",d[:],project);if e!=nil{return nil,e};defer rows.Close()
 var out []Member
 for rows.Next(){var m Member;if e=rows.Scan(&m.ID,&m.Email,&m.Role);e!=nil{return nil,e};out=append(out,m)}
 return out,rows.Err()
}
func(s Store) Invite(ctx context.Context,session,project,email,role string)(string,error){
 d,e:=identity.SessionDigest(session);if e!=nil||s.DB==nil||!uuidPattern.MatchString(project)||!validTeamRole(role){return "",ErrProof}
 email,e=identity.NormalizeEmail(email);if e!=nil{return "",e}
 token,proof,e:=identity.NewSession();if e!=nil{return "",e}
 _,e=s.DB.ExecContext(ctx,"SELECT workspace.invite_member($1,$2::uuid,$3,$4,$5)",d[:],project,email,role,proof[:])
 if e!=nil{return "",e};return token,nil
}
func(s Store) AcceptInvite(ctx context.Context,session,token string)(string,error){
 d,e:=identity.SessionDigest(session);if e!=nil||s.DB==nil{return "",ErrProof}
 proof,e:=identity.SessionDigest(token);if e!=nil{return "",ErrProof}
 var project string
 e=s.DB.QueryRowContext(ctx,"SELECT workspace.accept_invitation($1,$2)::text",d[:],proof[:]).Scan(&project)
 if e!=nil{return "",e};if !uuidPattern.MatchString(project){return "",ErrProof};return project,nil
}
func(s Store) ChangeMember(ctx context.Context,session,project,member,role string)error{
 d,e:=identity.SessionDigest(session);if e!=nil||s.DB==nil||!uuidPattern.MatchString(project)||!uuidPattern.MatchString(member)||(!validTeamRole(role)&&role!="revoke"){return ErrProof}
 _,e=s.DB.ExecContext(ctx,"SELECT workspace.change_member($1,$2::uuid,$3::uuid,$4)",d[:],project,member,role);return e
}
