//go:build linux

package release

import (
 "bytes"
 "crypto/sha256"
 "encoding/hex"
 "os"
 "path/filepath"
 "strings"
 "testing"
)

func TestInstallLocal(t *testing.T) {
 for _,mode:=range []string{"valid","tampered","wrong digest","unsafe archive","missing digest","downgrade"} {
  t.Run(mode,func(t *testing.T){
   root:=t.TempDir()
   releases,current:=filepath.Join(root,"releases"),filepath.Join(root,"current")
   if e:=os.Mkdir(releases,0755);e!=nil{t.Fatal(e)}
   bad:="";if mode=="unsafe archive"{bad="../escape.txt"}
   data,raw,_,_:=bundle(t,bad)
   sum:=sha256.Sum256(data);digest:=hex.EncodeToString(sum[:])
   minimum:="1.0.0"
   switch mode{case "tampered":data[0]^=1;case "wrong digest":digest=strings.Repeat("0",64);case "missing digest":digest="";case "downgrade":minimum="1.1.0"}
   _,err:=InstallLocal(releases,current,"release.zip",minimum,raw,digest,bytes.NewReader(data),func()error{return nil})
   if mode!="valid"{
    if err==nil{t.Fatal("unsafe local archive accepted")}
    if _,e:=os.Lstat(current);!os.IsNotExist(e){t.Fatal("unexpected activation",e)}
    return
   }
   if err!=nil{t.Fatal(err)}
   dir:=filepath.Join(releases,"1.0.0")
   trust,e:=os.ReadFile(filepath.Join(dir,"local-trust.json"));if e!=nil||!strings.Contains(string(trust),digest)||!strings.Contains(string(trust),`"signed":false`){t.Fatal("missing local trust receipt",e)}
   if _,e=os.Lstat(filepath.Join(dir,"signature.bin"));!os.IsNotExist(e){t.Fatal("unexpected signature",e)}
   if _,e=InstallLocal(releases,current,"release.zip",minimum,raw,digest,bytes.NewReader(data),func()error{return nil});e==nil{t.Fatal("overwrite accepted")}
  })
 }
}
