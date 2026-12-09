//go:build linux

package release

import (
 "errors"
 "os"
 "path/filepath"
 "syscall"
)

// TrustedDir checks the entire directory chain. No writable-by-other-users
// ancestor or symlink is allowed in the system installation layout.
func TrustedDir(dir string) error {
 if !filepath.IsAbs(dir)||filepath.Clean(dir)!=dir{return errors.New("absolute canonical directory required")}
 for p:=dir;;p=filepath.Dir(p){
  st,e:=os.Lstat(p);if e!=nil{return e}
  owner,ok:=st.Sys().(*syscall.Stat_t)
  if !ok||owner.Uid!=0||!st.IsDir()||st.Mode().Perm()&0022!=0{return errors.New("untrusted installation directory")}
  if p=="/"{return nil}
 }
}

// EnsureRuntimeDirectory permits traversal by the unprivileged services,
// even when the root installer was invoked with umask 077. Only new
// directories are chmodded; existing partial or private layouts fail closed.
func EnsureRuntimeDirectory(dir string) error {
 if err:=TrustedDir(filepath.Dir(dir));err!=nil{return err}
 if err:=createRuntimeDirectory(dir);err!=nil{return err}
 return TrustedDir(dir)
}

func createRuntimeDirectory(dir string)error{
 if !filepath.IsAbs(dir)||filepath.Clean(dir)!=dir{return errors.New("absolute canonical directory required")}
 err:=os.Mkdir(dir,0755)
 if err==nil{
  if err=os.Chmod(dir,0755);err!=nil{return err}
 }else if !errors.Is(err,os.ErrExist){return err}
 st,err:=os.Lstat(dir)
 if err!=nil{return err}
 if !st.IsDir()||st.Mode().Perm()!=0755{return errors.New("runtime directory must be mode 0755; inspect existing installation")}
 return nil
}
