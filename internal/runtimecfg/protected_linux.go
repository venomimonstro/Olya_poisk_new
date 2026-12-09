package runtimecfg

import (
 "errors"
 "io"
 "os"
 "path/filepath"
 "syscall"
 "strings"
)

// openProtected uses one descriptor for inspection and reading. O_NONBLOCK
// prevents a FIFO substitution from hanging startup; O_NOFOLLOW rejects a
// final-component symlink. Parent directories must remain operator-managed.
func openProtected(path string, limit int64, secret bool) ([]byte,error) {
 if !filepath.IsAbs(path)||filepath.Clean(path)!=path||limit<1{return nil,errors.New("absolute canonical configuration path required")}
 f,e:=os.OpenFile(path,os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK,0)
 if e!=nil{return nil,errors.New("configuration file unavailable")}
 defer f.Close()
 st,e:=f.Stat()
 if e!=nil||!st.Mode().IsRegular(){return nil,errors.New("invalid configuration file")}
 owner,ok:=st.Sys().(*syscall.Stat_t)
 if !ok||!protectedMode(path,st.Mode().Perm(),owner.Uid,uint32(os.Geteuid()),owner.Nlink,secret){return nil,errors.New("unsafe configuration file ownership or permissions")}
 if st.Size()<1||st.Size()>limit{return nil,errors.New("configuration file size invalid")}
 b,e:=io.ReadAll(io.LimitReader(f,limit+1))
 if e!=nil||int64(len(b))!=st.Size(){return nil,errors.New("configuration file size invalid or changed")}
 return b,nil
}

 // systemd LoadCredential may use a root-owned file with a read-only ACL
 // for the service UID. The group class bits then represent the ACL mask.
 // Only accept that mask in the private credential directory supplied by
 // systemd itself; ordinary files retain the original strict policy.
func protectedMode(path string, mode os.FileMode, uid,euid uint32, links uint64, secret bool) bool {
 if uid!=0&&uid!=euid||mode&0022!=0{return false}
 if !secret{return true}
 if links!=1{return false}
 if mode&0077==0{return true}
 dir:=os.Getenv("CREDENTIALS_DIRECTORY")
 if uid!=0||dir==""||filepath.Clean(dir)!=dir||filepath.Dir(path)!=dir{return false}
 if filepath.Dir(dir)!="/run/credentials"||!strings.HasPrefix(filepath.Base(dir),"oly-")||!strings.HasSuffix(dir,".service"){return false}
 // Read-only group ACL mask, no other permissions or execute bits.
 return mode==0440||mode==0640
}
