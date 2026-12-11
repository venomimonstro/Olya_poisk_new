package governor

import(
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"
 "strings"
 "syscall"
 "time"
)
type Override struct{
 Schema int `json:"schema"`
 Limit int `json:"limit"`
 IssuedAt time.Time `json:"issued_at"`
 ExpiresAt time.Time `json:"expires_at"`
}
func ParseOverride(raw string,maximum int,now time.Time)(*Override,error){
 if len(raw)>4096||maximum<1||maximum>15{return nil,errors.New("invalid override")}
 var v Override;d:=json.NewDecoder(strings.NewReader(raw));d.DisallowUnknownFields();var extra any
 if d.Decode(&v)!=nil||d.Decode(&extra)!=io.EOF||v.Schema!=1||v.Limit<0||v.Limit>maximum||v.IssuedAt.IsZero()||v.IssuedAt.After(now)||!v.ExpiresAt.After(v.IssuedAt)||v.ExpiresAt.Sub(v.IssuedAt)>time.Hour{return nil,errors.New("invalid override")}
 if !v.ExpiresAt.After(now){return nil,nil}
 return &v,nil
}
// The optional cap is root-owned and read-only to the service. It can
// reduce, never increase, the automatic ceiling. Malformed/unsafe state
// pauses optional work, not the critical loops.
func ReadOverride(path string,maximum int,now time.Time)(*Override,error){
 if path==""{return nil,nil}
 if !filepath.IsAbs(path)||filepath.Clean(path)!=path{return nil,errors.New("invalid override path")}
 dir:=filepath.Dir(path);real,e:=filepath.EvalSymlinks(dir);if e!=nil||real!=dir{return nil,errors.New("unsafe override directory")}
 for d:=dir;;d=filepath.Dir(d){
  info,e:=os.Stat(d);if e!=nil||!info.IsDir()||info.Mode().Perm()&0022!=0{return nil,errors.New("unsafe override parent")}
  st,ok:=info.Sys().(*syscall.Stat_t);if !ok||st.Uid!=0{return nil,errors.New("override parent not root owned")}
  if d=="/"{break}
 }
 f,e:=os.OpenFile(path,os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK,0)
 if os.IsNotExist(e){return nil,nil};if e!=nil{return nil,e};defer f.Close()
 info,e:=f.Stat();if e!=nil||!info.Mode().IsRegular()||info.Mode().Perm()&0022!=0{return nil,errors.New("unsafe override file")}
 st,ok:=info.Sys().(*syscall.Stat_t);if !ok||st.Uid!=0||st.Nlink!=1{return nil,errors.New("override file not trusted")}
 raw,e:=io.ReadAll(io.LimitReader(f,4097));if e!=nil{return nil,e}
 return ParseOverride(string(raw),maximum,now)
}
