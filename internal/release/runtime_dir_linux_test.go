//go:build linux

package release

import (
 "os"
 "path/filepath"
 "syscall"
 "testing"
)

func TestRuntimeDirectoryRestrictiveUmask(t *testing.T){
 root:=t.TempDir();p:=filepath.Join(root,"public")
 old:=syscall.Umask(0077);defer syscall.Umask(old)
 if e:=createRuntimeDirectory(p);e!=nil{t.Fatal(e)}
 st,e:=os.Stat(p);if e!=nil||st.Mode().Perm()!=0755{t.Fatal(st,e)}
 if e:=createRuntimeDirectory(p);e!=nil{t.Fatal(e)}
 if e:=os.Chmod(p,0700);e!=nil{t.Fatal(e)}
 if e:=createRuntimeDirectory(p);e==nil{t.Fatal("private existing dir widened")}
 st,e=os.Stat(p);if e!=nil||st.Mode().Perm()!=0700{t.Fatal(st,e)}
}
func TestRuntimeDirectoryRejectsLink(t *testing.T){
 root:=t.TempDir();p:=filepath.Join(root,"link")
 if e:=os.Symlink(root,p);e!=nil{t.Fatal(e)}
 if e:=createRuntimeDirectory(p);e==nil{t.Fatal("symlink accepted")}
}
