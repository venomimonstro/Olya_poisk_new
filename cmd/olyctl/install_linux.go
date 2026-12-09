//go:build linux

package main

import (
 "context"
 "crypto/ed25519"
 "encoding/json"
 "errors"
 "flag"
 "os"
 "os/exec"
 "path/filepath"
 "syscall"
 "strings"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/release"
)

var managedUnits=[]string{
 "oly-search.service","oly-worker.service","oly-crawl.service","oly-fetch.socket","oly-fetch.service","oly-fetch-egress.service",
 "oly-id.service","oly-id-retention.timer","oly-id-retention.service","oly-workspace.service",
 "oly-metrics.service","oly-metrics-retention.timer","oly-metrics-retention.service","oly-api.service",
 "oly-billing.service","oly-siterank.service","oly-siterank.timer","oly-coverage.service","oly-coverage.timer","oly-source-admin.service","oly-index.service",
}

func stoppedUnits()error{
 ctx,cancel:=context.WithTimeout(context.Background(),45*time.Second);defer cancel()
 for _,unit:=range managedUnits{
  cmd:=exec.CommandContext(ctx,"/usr/bin/systemctl","show","--property=LoadState","--property=ActiveState",unit)
  cmd.Env=[]string{"PATH=/usr/bin:/bin","LANG=C","SYSTEMD_PAGER=cat"}
  raw,e:=cmd.Output()
  if ctx.Err()!=nil{return errors.New("systemd inspection timed out")}
  state:=map[string]string{}
  for _,line:=range strings.Split(strings.TrimSpace(string(raw)),"\n"){k,v,ok:=strings.Cut(line,"=");if ok{state[k]=v}}
  if state["ActiveState"]!="inactive"||state["LoadState"]!="loaded"&&state["LoadState"]!="not-found"||e!=nil&&state["LoadState"]!="not-found"{return errors.New("service not confirmed inactive: "+unit)}
 }
 return nil
}

func install(args []string)error{
 fs:=flag.NewFlagSet("install",flag.ContinueOnError)
 manifest:=fs.String("manifest","","signed manifest file")
 signature:=fs.String("signature","","detached hexadecimal signature")
 public:=fs.String("public-key","","independently trusted hexadecimal public key")
 digest:=fs.String("sha256","","operator-trusted SHA-256 of locally built ZIP (no signature)")
 minimum:=fs.String("minimum-version","","trusted minimum release version")
 artifact:=fs.String("artifact","","signed ZIP artifact")
 if e:=fs.Parse(args);e!=nil{return e}
 if fs.NArg()!=0||*manifest==""||*minimum==""||*artifact==""{return errors.New("manifest, artifact and minimum version required")}
 local:=*digest!=""
 if local&&(*signature!=""||*public!="")||!local&&(*signature==""||*public==""){return errors.New("choose SHA-256 or signature and public key")}
 if local {
  for _,p:=range []string{*manifest,*artifact}{
   if !filepath.IsAbs(p)||filepath.Clean(p)!=p{return errors.New("canonical absolute local file required")}
   if e:=release.TrustedDir(filepath.Dir(p));e!=nil{return e}
   st,e:=os.Lstat(p);if e!=nil{return e}
   owner,ok:=st.Sys().(*syscall.Stat_t)
   if !ok||owner.Uid!=0||!st.Mode().IsRegular()||st.Mode().Perm()&0022!=0{return errors.New("untrusted local release file")}
  }
 }
 if os.Geteuid()!=0||os.Getenv("AIONET_INSTALL")!="REVIEWED_BACKUP_SCHEMA_AND_STOPPED_SERVICES"{return errors.New("root and explicit maintenance confirmation required")}
 if e:=release.TrustedDir("/opt");e!=nil{return e}
 // No replacement of an existing unmanaged directory or symlink.
 for _,dir:=range []string{"/opt/aionet","/opt/aionet/releases"}{
  if e:=release.EnsureRuntimeDirectory(dir);e!=nil{return e}
 }
 raw,e:=readLimited(*manifest,release.MaxManifest);if e!=nil{return e}
 var sig,key []byte
 if !local{
  sigraw,e:=readLimited(*signature,256);if e!=nil{return e}
  sig,e=release.DecodeHex(sigraw,ed25519.SignatureSize);if e!=nil{return e}
  keyraw,e:=readLimited(*public,256);if e!=nil{return e}
  key,e=release.DecodeHex(keyraw,ed25519.PublicKeySize);if e!=nil{return e}
 }
 f,e:=os.Open(*artifact);if e!=nil{return e};defer f.Close()
 st,e:=f.Stat();if e!=nil||!st.Mode().IsRegular(){return errors.New("regular artifact required")}
 var m release.Manifest
 if local{m,e=release.InstallLocal("/opt/aionet/releases","/opt/oly",*artifact,*minimum,raw,*digest,f,stoppedUnits)}else{m,e=release.Install("/opt/aionet/releases","/opt/oly",*artifact,*minimum,raw,sig,ed25519.PublicKey(key),f,stoppedUnits)}
 if e!=nil{return e}
 return json.NewEncoder(os.Stdout).Encode(map[string]any{"manifest":m,"signed":!local,"binary_release_activated":true,"services_started":false,"schema_migrated":false,"production_ready":false})
}

func rollback(args []string)error{
 fs:=flag.NewFlagSet("rollback",flag.ContinueOnError);target:=fs.String("target","","installed older version");pub:=fs.String("public-key","","trusted public key")
 if e:=fs.Parse(args);e!=nil{return e}
 if fs.NArg()!=0||*target==""||*pub==""||os.Geteuid()!=0||os.Getenv("AIONET_ROLLBACK")!="REVIEWED_BACKUP_IDENTICAL_SCHEMA_STOPPED_SERVICES"{return errors.New("explicit rollback maintenance confirmation required")}
 raw,e:=readLimited(*pub,256);if e!=nil{return e};key,e:=release.DecodeHex(raw,ed25519.PublicKeySize);if e!=nil{return e}
 if e=release.Rollback("/opt/aionet/releases","/opt/oly",*target,ed25519.PublicKey(key),stoppedUnits);e!=nil{return e}
 return json.NewEncoder(os.Stdout).Encode(map[string]any{"binary_rollback":true,"services_started":false,"schema_changed":false,"production_ready":false})
}
