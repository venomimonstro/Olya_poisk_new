package webmaster

import (
 "context"
 "database/sql"
 "database/sql/driver"
 "errors"
 "strings"
 "testing"
 "github.com/venomimonstro/Olya_poisk_new/internal/identity"
)
func(c reportConn)ExecContext(_ context.Context,q string,args []driver.NamedValue)(driver.Result,error){
 r,e:=c.q(q,args);if r!=nil{r.Close()};if e!=nil{return nil,e};return driver.RowsAffected(1),nil
}
func TestTeamInvitationAdapter(t *testing.T){
 session,digest,e:=identity.NewSession();if e!=nil{t.Fatal(e)}
 calls:=0;var invited []byte
 db:=sql.OpenDB(reportConnector{func(q string,args []driver.NamedValue)(driver.Rows,error){
  calls++
  if len(args)==0||string(args[0].Value.([]byte))!=string(digest[:]){t.Fatal("wrong session digest")}
  switch{
  case strings.Contains(q,"workspace.invite_member"):
   if len(args)!=5||args[1].Value!=reportProject||args[2].Value!="staff@mail.ru"||args[3].Value!="seo"{t.Fatal("wrong invitation scope")}
   invited=append([]byte(nil),args[4].Value.([]byte)...);return nil,nil
  case strings.Contains(q,"workspace.accept_invitation"):
   if len(args)!=2||string(args[1].Value.([]byte))!=string(invited){t.Fatal("wrong proof")}
   return &reportRows{columns:[]string{"project"},values:[][]driver.Value{{reportProject}}},nil
  case strings.Contains(q,"workspace.change_member"):
   if len(args)!=4||args[1].Value!=reportProject||args[2].Value!=reportProperty||args[3].Value!="revoke"{t.Fatal("wrong member scope")};return nil,nil
  default:return nil,errors.New("unexpected SQL")
  }
 }});defer db.Close()
 s:=Store{DB:db};ctx:=context.Background()
 for _,role:=range []string{"owner","admin","","revoke"}{if _,e=s.Invite(ctx,session,reportProject,"staff@mail.ru",role);e==nil{t.Fatal("invalid invitation role")}}
 if e=s.ChangeMember(ctx,session,reportProject,reportProperty,"owner");e==nil{t.Fatal("owner escalation")}
 if _,e=s.AcceptInvite(ctx,session,"bad");e==nil||calls!=0{t.Fatal("invalid request reached SQL")}
 token,e:=s.Invite(ctx,session,reportProject,"Staff@MAIL.RU","seo");if e!=nil{t.Fatal(e)}
 proof,e:=identity.SessionDigest(token);if e!=nil||string(proof[:])!=string(invited)||len(invited)!=32{t.Fatal("invalid digest")}
 project,e:=s.AcceptInvite(ctx,session,token);if e!=nil||project!=reportProject{t.Fatal(project,e)}
 if e=s.ChangeMember(ctx,session,reportProject,reportProperty,"revoke");e!=nil||calls!=3{t.Fatal(e,calls)}
}
