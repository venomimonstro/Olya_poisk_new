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
