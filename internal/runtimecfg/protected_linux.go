package runtimecfg

import (
 "errors"
 "io"
 "os"
 "path/filepath"
 "syscall"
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
 if !ok||owner.Uid!=0&&owner.Uid!=uint32(os.Geteuid())||st.Mode().Perm()&0022!=0||secret&&(st.Mode().Perm()&0077!=0||owner.Nlink!=1){return nil,errors.New("unsafe configuration file ownership or permissions")}
 if st.Size()<1||st.Size()>limit{return nil,errors.New("configuration file size invalid")}
 b,e:=io.ReadAll(io.LimitReader(f,limit+1))
 if e!=nil||int64(len(b))!=st.Size(){return nil,errors.New("configuration file size invalid or changed")}
 return b,nil
}
