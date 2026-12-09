package release

import (
 "archive/zip"
 "crypto/ed25519"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path"
 "path/filepath"
 "regexp"
 "strings"
)

const maxExpanded int64=2<<30
const maxEntry int64=256<<20
const maxFiles=2048
var partRE=regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
var binaries=map[string]bool{"olyctl":true,"oly-lab":true,"oly-service":true,"oly-fetch":true,"oly-metrics":true,"oly-id":true,"oly-workspace":true,"oly-seed":true,"oly-source":true,"oly-replay":true,"oly-index-check":true}

// Stage verifies a private copy of the exact signed ZIP bytes before
// extracting. It never runs code, overwrites releases, or activates services.
// parent and all ancestors must be controlled by the trusted operator.
func Stage(parent,filename,minimum string,raw,sig []byte,key ed25519.PublicKey,artifact io.Reader)(dir string,m Manifest,err error){
 return stage(parent,filename,minimum,raw,sig,key,"",artifact)
}

// Local trust is an explicit root-operator choice, not a signature.
func stage(parent,filename,minimum string,raw,sig []byte,key ed25519.PublicKey,localDigest string,artifact io.Reader)(dir string,m Manifest,err error){
 if !filepath.IsAbs(parent)||artifact==nil{return "",m,errors.New("private absolute stage directory required")}
 st,e:=os.Lstat(parent);if e!=nil||!st.IsDir()||st.Mode().Perm()&0077!=0{return "",m,errors.New("stage parent must be private directory")}
 root,e:=os.MkdirTemp(parent,"aionet-release-");if e!=nil{return "",m,e}
 success:=false;defer func(){if !success{os.RemoveAll(root)}}()
 archive,e:=os.OpenFile(filepath.Join(root,"bundle.zip"),os.O_CREATE|os.O_EXCL|os.O_RDWR,0600);if e!=nil{return "",m,e};defer archive.Close()
 if localDigest!="" {
  if !digestRE.MatchString(localDigest){return "",m,errors.New("invalid trusted SHA-256")}
  m,e=verifyContent(raw,minimum,filename,io.TeeReader(artifact,archive))
  if e==nil&&m.SHA256!=localDigest{e=errors.New("trusted SHA-256 mismatch")}
 }else{m,e=Verify(raw,sig,key,minimum,filename,io.TeeReader(artifact,archive))}
 if e!=nil{return "",m,e}
 if e=archive.Sync();e!=nil{return "",m,e}
 z,e:=zip.NewReader(archive,m.Size);if e!=nil{return "",m,e}
 if len(z.File)<1||len(z.File)>maxFiles{return "",m,errors.New("archive entry limit")}
 payload:=filepath.Join(root,"payload");if e=os.Mkdir(payload,0700);e!=nil{return "",m,e}
 seen:=map[string]bool{};present:=map[string]bool{};var total int64
 for _,f:=range z.File{
  name:=strings.TrimSuffix(f.Name,"/");isDir:=f.FileInfo().IsDir()
  mode,ok:=entryMode(name,isDir)
  if !ok||seen[name]||(!isDir&&!f.Mode().IsRegular())||f.Flags&1!=0{return "",m,errors.New("unsafe archive entry")}
  seen[name]=true
  dst:=filepath.Join(payload,filepath.FromSlash(name))
  if isDir{if f.UncompressedSize64!=0{return "",m,errors.New("invalid directory entry")};if e=os.MkdirAll(dst,0700);e!=nil{return "",m,e};continue}
  if f.UncompressedSize64>uint64(maxEntry)||int64(f.UncompressedSize64)>maxExpanded-total{return "",m,errors.New("expanded archive limit")}
  if e=os.MkdirAll(filepath.Dir(dst),0700);e!=nil{return "",m,e}
  if e=extractEntry(f,dst,mode);e!=nil{return "",m,e}
  total+=int64(f.UncompressedSize64);present[name]=true
 }
 for _,name:=range []string{"bin/olyctl","bin/oly-service","bin/oly-fetch","bin/oly-id","bin/oly-workspace","bin/oly-metrics","bin/oly-seed","bin/oly-source","bin/oly-replay","db/migrations/0001_identity.sql"}{if !present[name]{return "",m,errors.New("incomplete release bundle")}}
 receipt,e:=json.Marshal(m);if e!=nil{return "",m,e}
 metadata:=map[string][]byte{"manifest.json":raw,"verified.json":receipt}
 if localDigest!=""{metadata["local-trust.json"]=[]byte(`{"mode":"local-root-sha256","signed":false,"sha256":"`+localDigest+`"}`+"\n")}else{metadata["signature.bin"]=sig}
 for name,data:=range metadata{if e=os.WriteFile(filepath.Join(root,name),data,0600);e!=nil{return "",m,e}}
 success=true;return root,m,nil
}

func entryMode(name string,isDir bool)(os.FileMode,bool){
 if name==""||len(name)>512||strings.ContainsAny(name,"\\:")||path.Clean(name)!=name||strings.HasPrefix(name,"/"){return 0,false}
 parts:=strings.Split(name,"/");if len(parts)>8{return 0,false}
 for _,p:=range parts{if !partRE.MatchString(p){return 0,false};switch strings.ToLower(p){case "secrets","credentials","keys","private":return 0,false}}
 switch parts[0]{
 case "bin":
  if isDir{return 0700,len(parts)==1}
  return 0700,len(parts)==2&&binaries[parts[1]]
 case "db","deploy","docs","scripts":
  if len(parts)>=2&&parts[0]=="deploy"&&parts[1]=="config"{
   if isDir{return 0700,len(parts)==2}
   return 0600,len(parts)==3&&strings.HasSuffix(name,".example.json")
  }
  if isDir{return 0700,true}
  if len(parts)<2{return 0,false}
  switch path.Ext(name){case ".sql",".json",".md",".conf",".inc",".service",".socket",".timer",".py",".sh",".txt":return 0600,true}
 case "README.md","STATUS.md":return 0600,!isDir&&len(parts)==1
 }
 return 0,false
}
func extractEntry(f *zip.File,dst string,mode os.FileMode)error{
 r,e:=f.Open();if e!=nil{return e};defer r.Close()
 out,e:=os.OpenFile(dst,os.O_CREATE|os.O_EXCL|os.O_WRONLY,mode);if e!=nil{return e}
 n,e:=io.Copy(out,io.LimitReader(r,int64(f.UncompressedSize64)+1));closeErr:=out.Close()
 if e!=nil{return e};if closeErr!=nil{return closeErr}
 if n!=int64(f.UncompressedSize64){return errors.New("archive size mismatch")};return nil
}
