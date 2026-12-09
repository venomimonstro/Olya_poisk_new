package release

import (
 "fmt"
 "os"
 "path/filepath"
 "testing"
)

func writeInstallFixture(t *testing.T,root string){
 t.Helper()
 paths:=append([]string(nil),requiredInstallPaths...)
 for i:=2;i<70;i++{paths=append(paths,fmt.Sprintf("db/migrations/%04d_fixture.sql",i))}
 for _,name:=range paths{
  p:=filepath.Join(root,name)
  if e:=os.MkdirAll(filepath.Dir(p),0700);e!=nil{t.Fatal(e)}
  if e:=os.WriteFile(p,[]byte("fixture"),0600);e!=nil{t.Fatal(e)}
 }
}
func TestInstallPayloadCompleteness(t *testing.T){
 root:=t.TempDir();writeInstallFixture(t,root)
 if e:=requireInstallPayload(root);e!=nil{t.Fatal(e)}
 for _,name:=range []string{"scripts/private_install.py","scripts/startup_preflight.py","bin/oly-index-check","deploy/systemd/oly-index.service","deploy/db/ai_wordstat_roles.sql","db/migrations/0070_ai_budget_boundary.sql","db/migrations/0035_fixture.sql"}{
  p:=filepath.Join(root,name)
  if e:=os.Remove(p);e!=nil{t.Fatal(e)}
  if e:=requireInstallPayload(root);e==nil{t.Fatal("missing asset accepted",name)}
  if e:=os.WriteFile(p,[]byte("fixture"),0600);e!=nil{t.Fatal(e)}
 }
}
func TestInstallPayloadRejectsEmptyAndDuplicate(t *testing.T){
 root:=t.TempDir();writeInstallFixture(t,root)
 p:=filepath.Join(root,"scripts/private_install.py")
 if e:=os.Truncate(p,0);e!=nil{t.Fatal(e)}
 if e:=requireInstallPayload(root);e==nil{t.Fatal("empty script accepted")}
 if e:=os.WriteFile(p,[]byte("fixture"),0600);e!=nil{t.Fatal(e)}
 if e:=os.WriteFile(filepath.Join(root,"db/migrations/0035_duplicate.sql"),[]byte("fixture"),0600);e!=nil{t.Fatal(e)}
 if e:=requireInstallPayload(root);e==nil{t.Fatal("duplicate ordinal accepted")}
}
