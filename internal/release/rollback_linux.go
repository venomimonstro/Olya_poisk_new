//go:build linux
package release

import (
 "crypto/ed25519"
 "crypto/sha256"
 "encoding/json"
 "errors"
 "io"
 "io/fs"
 "os"
 "path/filepath"
 "strings"
 "syscall"
)

func fileHashes(root string, schemaOnly bool)(map[string][32]byte,error){
 out:=map[string][32]byte{}
 err:=filepath.WalkDir(root,func(p string,d fs.DirEntry,e error)error{
  if e!=nil{return e};rel,e:=filepath.Rel(root,p);if e!=nil{return e}
  if d.IsDir(){return nil}
  if schemaOnly&&!strings.HasPrefix(rel,"db"+string(os.PathSeparator)){return nil}
  st,e:=d.Info();if e!=nil||!st.Mode().IsRegular()||st.Size()>maxEntry||len(out)>=maxFiles{return errors.New("invalid release file")}
  f,e:=os.Open(p);if e!=nil{return e};defer f.Close()
  h:=sha256.New();n,e:=io.Copy(h,io.LimitReader(f,maxEntry+1));if e!=nil||n!=st.Size(){return errors.New("release read failed")}
  var hash [32]byte;copy(hash[:],h.Sum(nil));out[rel]=hash;return nil
 })
 return out,err
}
func equalHashes(a,b map[string][32]byte)bool{
 if len(a)!=len(b){return false};for k,v:=range a{if w,ok:=b[k];!ok||w!=v{return false}};return true
}
// Rollback is restricted to already installed, signed, identical-schema
// releases. Never runs reverse migrations or reduces the install floor.
func Rollback(releases,current,target string,key ed25519.PublicKey,quiescent func()error)error{
 if !versionRE.MatchString(target)||len(key)!=ed25519.PublicKeySize||quiescent==nil{return errors.New("invalid rollback configuration")}
 if e:=TrustedDir(releases);e!=nil{return e};if e:=TrustedDir(filepath.Dir(current));e!=nil{return e}
 lock,e:=os.OpenFile(filepath.Join(releases,".install.lock"),os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW,0600);if e!=nil{return e};defer lock.Close()
 if e=syscall.Flock(int(lock.Fd()),syscall.LOCK_EX|syscall.LOCK_NB);e!=nil{return errors.New("another activation active")};defer syscall.Flock(int(lock.Fd()),syscall.LOCK_UN)
 active,e:=installedVersion(releases,current);if e!=nil||active==""||!lowerVersion(target,active){return errors.New("rollback must target older installed release")}
 if e=quiescent();e!=nil{return e}
 dest:=filepath.Join(releases,target);if e=TrustedDir(dest);e!=nil{return e};if e=TrustedDir(filepath.Join(dest,"payload"));e!=nil{return e}
 read:=func(name string,limit int64)([]byte,error){f,e:=os.Open(filepath.Join(dest,name));if e!=nil{return nil,e};defer f.Close();st,e:=f.Stat();if e!=nil||!st.Mode().IsRegular()||st.Size()>limit{return nil,errors.New("invalid rollback receipt")};return io.ReadAll(io.LimitReader(f,limit+1))}
 raw,e:=read("manifest.json",MaxManifest);if e!=nil{return e};sig,e:=read("signature.bin",ed25519.SignatureSize);if e!=nil{return e}
 f,e:=os.Open(filepath.Join(dest,"bundle.zip"));if e!=nil{return e};defer f.Close()
 work,e:=os.MkdirTemp(releases,".rollback-check-");if e!=nil{return e};defer os.RemoveAll(work)
 var declared Manifest;if e=json.Unmarshal(raw,&declared);e!=nil{return e}
 stage,m,e:=Stage(work,declared.Artifact,target,raw,sig,key,f);if e!=nil||m.Version!=target{return errors.New("rollback signature/version rejected")}
 verified,e:=fileHashes(filepath.Join(stage,"payload"),false);if e!=nil{return e};installed,e:=fileHashes(filepath.Join(dest,"payload"),false);if e!=nil||!equalHashes(verified,installed){return errors.New("installed payload differs from signed archive")}
 prior,e:=fileHashes(filepath.Join(stage,"payload"),true);if e!=nil||len(prior)==0{return errors.New("missing rollback schema")}
 now,e:=fileHashes(filepath.Join(releases,active,"payload"),true);if e!=nil||!equalHashes(prior,now){return errors.New("schema mismatch: use isolated restore, not binary rollback")}
 if e=quiescent();e!=nil{return e};actual,e:=installedVersion(releases,current);if e!=nil||actual!=active{return errors.New("active version changed")}
 tmp,e:=os.MkdirTemp(filepath.Dir(current),".aionet-rollback-");if e!=nil{return e};defer os.RemoveAll(tmp)
 link:=filepath.Join(tmp,"current");if e=os.Symlink(filepath.Join(dest,"payload"),link);e!=nil{return e}
 if e=os.Rename(link,current);e!=nil{return e};if e=syncPath(filepath.Dir(current));e!=nil{return errors.New("rollback durability uncertain; inspect current symlink")};return nil
}
