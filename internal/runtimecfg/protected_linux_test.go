package runtimecfg

import (
 "os"
 "path/filepath"
 "syscall"
 "testing"
 "time"
)

func TestProtectedFile(t *testing.T){
 dir:=t.TempDir();p:=filepath.Join(dir,"secret")
 if e:=os.WriteFile(p,[]byte("secret"),0600);e!=nil{t.Fatal(e)}
 if b,e:=openProtected(p,32,true);e!=nil||string(b)!="secret"{t.Fatal(e)}
 for _,mode:=range []os.FileMode{0640,0660,0644,0666}{
  if e:=os.Chmod(p,mode);e!=nil{t.Fatal(e)}
  if _,e:=openProtected(p,32,true);e==nil{t.Fatal("unsafe mode",mode)}
 }
 if e:=os.Chmod(p,0600);e!=nil{t.Fatal(e)}
 if _,e:=openProtected(p,3,true);e==nil{t.Fatal("oversized file")}
 link:=p+".link";if e:=os.Symlink(p,link);e!=nil{t.Fatal(e)}
 if _,e:=openProtected(link,32,true);e==nil{t.Fatal("symlink accepted")}
 hard:=p+".hard";if e:=os.Link(p,hard);e!=nil{t.Fatal(e)}
 if _,e:=openProtected(p,32,true);e==nil{t.Fatal("hardlinked secret")}
 if _,e:=openProtected(dir,32,false);e==nil{t.Fatal("directory accepted")}
 if _,e:=openProtected(dir+"/../"+filepath.Base(dir)+"/secret",32,false);e==nil{t.Fatal("noncanonical path")}
}

func TestProtectedFIFO(t *testing.T){
 path:=filepath.Join(t.TempDir(),"fifo")
 if e:=syscall.Mkfifo(path,0600);e!=nil{t.Fatal(e)}
 done:=make(chan error,1)
 go func(){_,e:=openProtected(path,32,true);done<-e}()
 select{case e:=<-done:if e==nil{t.Fatal("FIFO accepted")};case <-time.After(time.Second):t.Fatal("FIFO blocked reader")}
}

func TestSystemdCredentialMode(t *testing.T){
 dir:="/run/credentials/oly-search.service"
 t.Setenv("CREDENTIALS_DIRECTORY",dir)
 p:=dir+"/postgres_dsn"
 for _,mode:=range []os.FileMode{0400,0600,0440,0640}{
  if !protectedMode(p,mode,0,123,1,true){t.Fatal("valid credential rejected",mode)}
 }
 for _,mode:=range []os.FileMode{0444,0660,0644,0450,0641}{
  if protectedMode(p,mode,0,123,1,true){t.Fatal("unsafe credential accepted",mode)}
 }
 if protectedMode("/tmp/postgres_dsn",0640,0,123,1,true)||protectedMode(p,0640,123,123,1,true)||protectedMode(p,0640,0,123,2,true){t.Fatal("unsafe exception")}
 t.Setenv("CREDENTIALS_DIRECTORY","/tmp")
 if protectedMode("/tmp/postgres_dsn",0640,0,123,1,true){t.Fatal("untrusted directory")}
}
