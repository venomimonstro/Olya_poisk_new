package main

import (
 "crypto/ed25519"
 "encoding/hex"
 "encoding/json"
 "errors"
 "flag"
 "os"
 "path/filepath"

 "github.com/venomimonstro/Olya_poisk_new/internal/release"
)

// Do not run this command on a production server or connected build host.
func sign(args []string)error{
 fs:=flag.NewFlagSet("sign",flag.ContinueOnError)
 manifest:=fs.String("manifest","","reviewed manifest")
 artifact:=fs.String("artifact","","reviewed ZIP")
 seedFile:=fs.String("seed-file","","offline private 32-byte seed in hex")
 minimum:=fs.String("minimum-version","","trusted minimum release version")
 output:=fs.String("signature-out","","new detached hexadecimal signature file")
 if e:=fs.Parse(args);e!=nil{return e}
 if fs.NArg()!=0||*manifest==""||*artifact==""||*minimum==""||!filepath.IsAbs(*seedFile)||!filepath.IsAbs(*output){return errors.New("all signing options required")}
 if os.Getenv("AIONET_SIGN")!="REVIEWED_ARTIFACT_ON_OFFLINE_SIGNER"{return errors.New("offline review confirmation required")}
 st,e:=os.Lstat(*seedFile);if e!=nil||!st.Mode().IsRegular()||st.Mode().Perm()&0077!=0{return errors.New("private regular seed file required")}
 seedRaw,e:=readLimited(*seedFile,128);if e!=nil{return errors.New("seed unavailable")};defer clear(seedRaw)
 seed,e:=release.DecodeHex(seedRaw,ed25519.SeedSize);if e!=nil{return errors.New("invalid seed")};defer clear(seed)
 raw,e:=readLimited(*manifest,release.MaxManifest);if e!=nil{return e}
 f,e:=os.Open(*artifact);if e!=nil{return e};defer f.Close()
 st,e=f.Stat();if e!=nil||!st.Mode().IsRegular(){return errors.New("regular artifact required")}
 sig,pub,m,e:=release.Sign(raw,seed,*minimum,*artifact,f);if e!=nil{return e}
 out,e:=os.OpenFile(*output,os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600);if e!=nil{return e}
 done:=false;defer func(){out.Close();if !done{os.Remove(*output)}}()
 if _,e=out.WriteString(hex.EncodeToString(sig)+"\n");e!=nil{return e}
 if e=out.Sync();e!=nil{return e}
 if e=out.Close();e!=nil{return e};done=true
 return json.NewEncoder(os.Stdout).Encode(map[string]any{"signed":true,"manifest":m,"public_key_hex":hex.EncodeToString(pub),"production_ready":false})
}
