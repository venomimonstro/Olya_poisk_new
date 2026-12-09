//go:build linux

package release

import (
 "crypto/ed25519"
 "errors"
 "io"
 "io/fs"
 "os"
 "path/filepath"
 "syscall"
)

func syncPath(path string)error{
 f,e:=os.Open(path);if e!=nil{return e};defer f.Close();return f.Sync()
}

func installedVersion(releases,current string)(string,error){
 target,e:=os.Readlink(current)
 if errors.Is(e,os.ErrNotExist){return "",nil}
 if e!=nil{return "",errors.New("current path must be a managed symlink")}
 v:=filepath.Base(filepath.Dir(target))
 if !versionRE.MatchString(v)||target!=filepath.Join(releases,v,"payload"){return "",errors.New("unrecognized current release target")}
 st,e:=os.Lstat(target);if e!=nil||!st.IsDir(){return "",errors.New("current release missing")}
 return v,nil
}

// Install verifies fresh archive bytes, prepares a new versioned directory,
// and atomically replaces the managed current symlink. The caller must own
// all ancestors and hold an external maintenance window; quiescent verifies
// that services are stopped immediately before activation. Never starts a
// service or applies a migration. A failed activation retains the prepared
// version for diagnosis; an existing version is never overwritten.
func Install(releases,current,filename,minimum string,raw,sig []byte,key ed25519.PublicKey,artifact io.Reader,quiescent func()error)(Manifest,error){
 return install(releases,current,filename,minimum,raw,sig,key,"",artifact,quiescent)
}

// InstallLocal uses the same atomic activation and archive validation as
// Install, with explicit operator-trusted SHA-256 rather than a signature.
func InstallLocal(releases,current,filename,minimum string,raw []byte,digest string,artifact io.Reader,quiescent func()error)(Manifest,error){
 if !digestRE.MatchString(digest){return Manifest{},errors.New("explicit SHA-256 required")}
 return install(releases,current,filename,minimum,raw,nil,nil,digest,artifact,quiescent)
}
func install(releases,current,filename,minimum string,raw,sig []byte,key ed25519.PublicKey,localDigest string,artifact io.Reader,quiescent func()error)(Manifest,error){
 var m Manifest
 if !filepath.IsAbs(releases)||filepath.Clean(releases)!=releases||!filepath.IsAbs(current)||filepath.Clean(current)!=current||quiescent==nil||!versionRE.MatchString(minimum){return m,errors.New("invalid install configuration")}
 st,e:=os.Lstat(releases);if e!=nil||!st.IsDir()||st.Mode().Perm()&0022!=0{return m,errors.New("invalid release directory")}
 // The directory is trusted; use a cooperative lock for all activations.
 lock,e:=os.OpenFile(filepath.Join(releases,".install.lock"),os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW,0600);if e!=nil{return m,e};defer lock.Close()
 if e=syscall.Flock(int(lock.Fd()),syscall.LOCK_EX|syscall.LOCK_NB);e!=nil{return m,errors.New("another installation is active")}
 defer syscall.Flock(int(lock.Fd()),syscall.LOCK_UN)
 old,e:=installedVersion(releases,current);if e!=nil{return m,e}
 if old!=""&&lowerVersion(minimum,old){minimum=old}
 entries,e:=os.ReadDir(releases);if e!=nil{return m,e};for _,v:=range entries{if v.IsDir()&&versionRE.MatchString(v.Name())&&lowerVersion(minimum,v.Name()){minimum=v.Name()}}
 if e=quiescent();e!=nil{return m,e}
 work,e:=os.MkdirTemp(releases,".prepare-");if e!=nil{return m,e};defer os.RemoveAll(work)
 staged,m,e:=stage(work,filename,minimum,raw,sig,key,localDigest,artifact);if e!=nil{return m,e}
 if m.Version==old{return m,errors.New("current version already active")}
 dest:=filepath.Join(releases,m.Version)
 if _,e=os.Lstat(dest);!errors.Is(e,os.ErrNotExist){return m,errors.New("release version already exists or is inaccessible")}
 // Permit runtime users to traverse and execute only the public payload.
 // The signed ZIP and receipt remain private (0600).
 payload:=filepath.Join(staged,"payload")
 if e=requireInstallPayload(payload);e!=nil{return m,e}
 e=filepath.WalkDir(payload,func(p string,d fs.DirEntry,err error)error{
  if err!=nil{return err}
  if d.IsDir(){return os.Chmod(p,0755)}
  info,e:=d.Info();if e!=nil||!info.Mode().IsRegular(){return errors.New("invalid staged file")}
  mode:=os.FileMode(0444);if info.Mode().Perm()&0100!=0{mode=0555}
  if e=os.Chmod(p,mode);e!=nil{return e};return syncPath(p)
 });if e!=nil{return m,e}
 // Sync directories bottom-up and private verification metadata.
 var dirs []string
 e=filepath.WalkDir(staged,func(p string,d fs.DirEntry,err error)error{if err!=nil{return err};if d.IsDir(){dirs=append(dirs,p);return nil};return syncPath(p)});if e!=nil{return m,e}
 if e=os.Chmod(staged,0755);e!=nil{return m,e}
 for i:=len(dirs)-1;i>=0;i--{if e=syncPath(dirs[i]);e!=nil{return m,e}}
 if e=os.Rename(staged,dest);e!=nil{return m,e}
 if e=syncPath(releases);e!=nil{return m,e}
 if e=quiescent();e!=nil{return m,e}
 actual,e:=installedVersion(releases,current);if e!=nil||actual!=old{return m,errors.New("current release changed during installation")}
 temp,e:=os.MkdirTemp(filepath.Dir(current),".aionet-activate-");if e!=nil{return m,e};defer os.RemoveAll(temp)
 link:=filepath.Join(temp,"current")
 if e=os.Symlink(filepath.Join(dest,"payload"),link);e!=nil{return m,e}
 if e=os.Rename(link,current);e!=nil{return m,e}
 // A failure here means activation may already be visible. Never auto-rollback.
 if e=syncPath(filepath.Dir(current));e!=nil{return m,errors.New("activation durability uncertain; inspect current symlink")}
 return m,nil
}
