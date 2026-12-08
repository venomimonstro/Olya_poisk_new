package release

import (
 "archive/zip"
 "bytes"
 "crypto/ed25519"
 "crypto/rand"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "os"
 "path/filepath"
 "testing"
)
func bundle(t *testing.T,bad string)([]byte,[]byte,[]byte,ed25519.PublicKey){
 t.Helper();var b bytes.Buffer;z:=zip.NewWriter(&b)
 for _,name:=range []string{"bin/olyctl","bin/oly-lab","bin/oly-service","bin/oly-fetch","bin/oly-id","bin/oly-workspace","bin/oly-metrics","bin/oly-seed","bin/oly-source","bin/oly-replay","bin/oly-index-check","db/migrations/0001_identity.sql","deploy/config/search.example.json"}{w,e:=z.Create(name);if e!=nil{t.Fatal(e)};w.Write([]byte("fixture"))}
 if bad!=""{h:=&zip.FileHeader{Name:bad};if bad=="docs/link.txt"{h.SetMode(os.ModeSymlink|0777)};w,e:=z.CreateHeader(h);if e!=nil{t.Fatal(e)};w.Write([]byte("invalid"))}
 if e:=z.Close();e!=nil{t.Fatal(e)}
 sum:=sha256.Sum256(b.Bytes());raw,e:=json.Marshal(Manifest{1,"1.0.0","release.zip",int64(b.Len()),hex.EncodeToString(sum[:])});if e!=nil{t.Fatal(e)}
 pub,priv,e:=ed25519.GenerateKey(rand.Reader);if e!=nil{t.Fatal(e)}
 return b.Bytes(),raw,ed25519.Sign(priv,raw),pub
}
func TestStage(t *testing.T){
 for _,bad:=range []string{"","../escape.txt","docs/link.txt","bin/unknown","bin/olyctl","docs/../../escape.txt","deploy/config/real.json","deploy/config/nested/search.example.json","deploy/secrets/a.txt","docs/Private/a.txt","scripts/credentials/a.json"}{
  t.Run(bad,func(t *testing.T){
   parent:=t.TempDir();if e:=os.Chmod(parent,0700);e!=nil{t.Fatal(e)}
   data,raw,sig,pub:=bundle(t,bad)
   dir,m,e:=Stage(parent,"release.zip","1.0.0",raw,sig,pub,bytes.NewReader(data))
   if bad!=""{if e==nil{t.Fatal("unsafe archive accepted")};entries,_:=os.ReadDir(parent);if len(entries)!=0{t.Fatal("partial stage left behind")};return}
   if e!=nil||m.Version!="1.0.0"{t.Fatal(m,e)}
   for _,name:=range []string{"oly-service","oly-index-check","oly-lab"}{
    got,e:=os.ReadFile(filepath.Join(dir,"payload/bin",name));if e!=nil||string(got)!="fixture"{t.Fatal(e)}
    st,e:=os.Stat(filepath.Join(dir,"payload/bin",name));if e!=nil||st.Mode().Perm()!=0700{t.Fatal(e)}
   }
   if _,_,e=Stage(parent,"release.zip","1.1.0",raw,sig,pub,bytes.NewReader(data));e==nil{t.Fatal("downgrade accepted")}
   data[0]^=1;if _,_,e=Stage(parent,"release.zip","1.0.0",raw,sig,pub,bytes.NewReader(data));e==nil{t.Fatal("tampering accepted")}
  })
 }
}
