package siterank

import(
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"
 "strings"
 "syscall"
)
const checkpointMaxBytes=4<<20
// StateFile is a single-writer private lab artifact. Keep lock across load,
// calculation and atomic replacement; a crash releases the OS lock.
type StateFile struct{path string;lock *os.File}
func privateRegular(info os.FileInfo)bool{
 st,ok:=info.Sys().(*syscall.Stat_t)
 return ok&&info.Mode().IsRegular()&&info.Mode().Perm()&0077==0&&st.Uid==uint32(os.Geteuid())&&st.Nlink==1
}
func OpenState(path string)(*StateFile,error){
 if !filepath.IsAbs(path)||filepath.Clean(path)!=path||filepath.Ext(path)!=".json"{return nil,errors.New("canonical state path required")}
 dir:=filepath.Dir(path);real,e:=filepath.EvalSymlinks(dir);if e!=nil||real!=dir{return nil,errors.New("unsafe state directory")}
 info,e:=os.Stat(dir);if e!=nil||!info.IsDir()||info.Mode().Perm()&0077!=0{return nil,errors.New("private state directory required")}
 st,ok:=info.Sys().(*syscall.Stat_t);if !ok||st.Uid!=uint32(os.Geteuid()){return nil,errors.New("state directory owner mismatch")}
 f,e:=os.OpenFile(path+".lock",os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW,0600);if e!=nil{return nil,e}
 info,e=f.Stat();if e!=nil||!privateRegular(info){f.Close();return nil,errors.New("unsafe state lock")}
 if e=syscall.Flock(int(f.Fd()),syscall.LOCK_EX|syscall.LOCK_NB);e!=nil{f.Close();return nil,e}
 return &StateFile{path:path,lock:f},nil
}
func(s *StateFile) Close()error{if s==nil||s.lock==nil{return nil};e:=s.lock.Close();s.lock=nil;return e}
func(s *StateFile) Load()(*Checkpoint,error){
 if s==nil||s.lock==nil{return nil,errors.New("state not locked")}
 f,e:=os.OpenFile(s.path,os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK,0);if os.IsNotExist(e){return nil,nil};if e!=nil{return nil,e};defer f.Close()
 info,e:=f.Stat();if e!=nil||!privateRegular(info){return nil,errors.New("unsafe checkpoint")}
 // Invalid ordinary state is discarded as a hint; unsafe files are not.
 if info.Size()>checkpointMaxBytes{return nil,nil}
 raw,e:=io.ReadAll(io.LimitReader(f,checkpointMaxBytes+1));if e!=nil{return nil,e};if len(raw)>checkpointMaxBytes{return nil,nil}
 var c Checkpoint;d:=json.NewDecoder(strings.NewReader(string(raw)));d.DisallowUnknownFields();var extra any
 if d.Decode(&c)!=nil||d.Decode(&extra)!=io.EOF||!c.valid(){return nil,nil};return &c,nil
}
func(s *StateFile) Save(c *Checkpoint)error{
 if s==nil||s.lock==nil{return errors.New("state not locked")}
 if info,e:=os.Lstat(s.path);e==nil{if !privateRegular(info){return errors.New("unsafe checkpoint destination")}}else if !os.IsNotExist(e){return e}
 dir:=filepath.Dir(s.path)
 if c==nil{if e:=os.Remove(s.path);e!=nil&&!os.IsNotExist(e){return e}}else{
  if !c.valid(){return errors.New("invalid checkpoint")}
  raw,e:=json.Marshal(c);if e!=nil||len(raw)+1>checkpointMaxBytes{return errors.New("checkpoint size")}
  f,e:=os.CreateTemp(dir,".rank-state-");if e!=nil{return e};defer os.Remove(f.Name());defer f.Close()
  if _,e=f.Write(append(raw,'\n'));e!=nil{return e};if e=f.Sync();e!=nil{return e};if e=f.Close();e!=nil{return e};if e=os.Rename(f.Name(),s.path);e!=nil{return e}
 }
 parent,e:=os.Open(dir);if e!=nil{return e};defer parent.Close();return parent.Sync()
}
