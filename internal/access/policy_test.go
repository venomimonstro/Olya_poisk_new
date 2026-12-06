package access

import "testing"

func TestPolicy(t *testing.T) {
 roles:=[]Role{Owner,SEO,Analyst,Developer,Finance,Viewer,"admin",""}
 permissions:=[]Permission{ReadProject,ManageMembers,ManageProperty,RequestCrawl,ReadAnalytics,ManageAPI,ManageBilling,"unknown"}
 expected:=map[Role]string{Owner:"11111110",SEO:"10011000",Analyst:"10001000",Developer:"10000100",Finance:"10000010",Viewer:"10000000"}
 for _,r:=range roles {
  for i,p:=range permissions {
   m:=Membership{"a","p",r,true}
   want:=expected[r]!="" && expected[r][i]=='1'
   if Allows("a","p",m,p)!=want {t.Fatalf("%s %s",r,p)}
   if Allows("b","p",m,p)||Allows("a","other",m,p){t.Fatal("cross tenant")}
   m.Active=false
   if Allows("a","p",m,p){t.Fatal("inactive membership")}
  }
 }
}
