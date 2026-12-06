package main

import(
 "crypto/ed25519"
 "encoding/json"
 "errors"
 "flag"
 "os"

 "github.com/venomimonstro/Olya_poisk_new/internal/release"
)
func stage(args []string)error{
 fs:=flag.NewFlagSet("stage",flag.ContinueOnError)
 manifest:=fs.String("manifest","","signed manifest file")
 signature:=fs.String("signature","","detached hexadecimal signature")
 public:=fs.String("public-key","","independently trusted hexadecimal public key")
 minimum:=fs.String("minimum-version","","trusted minimum release version")
 artifact:=fs.String("artifact","","signed ZIP artifact")
 parent:=fs.String("parent","","existing private absolute stage parent")
 if e:=fs.Parse(args);e!=nil{return e}
 if fs.NArg()!=0||*manifest==""||*signature==""||*public==""||*minimum==""||*artifact==""||*parent==""{return errors.New("all stage options required")}
 raw,e:=readLimited(*manifest,release.MaxManifest);if e!=nil{return e}
 sigraw,e:=readLimited(*signature,256);if e!=nil{return e}
 sig,e:=release.DecodeHex(sigraw,ed25519.SignatureSize);if e!=nil{return e}
 keyraw,e:=readLimited(*public,256);if e!=nil{return e}
 key,e:=release.DecodeHex(keyraw,ed25519.PublicKeySize);if e!=nil{return e}
 f,e:=os.Open(*artifact);if e!=nil{return e};defer f.Close()
 st,e:=f.Stat();if e!=nil||!st.Mode().IsRegular(){return errors.New("regular artifact required")}
 dir,m,e:=release.Stage(*parent,*artifact,*minimum,raw,sig,ed25519.PublicKey(key),f)
 if e!=nil{return e}
 return json.NewEncoder(os.Stdout).Encode(map[string]any{"stage":dir,"manifest":m,"verified":true,"activated":false})
}
