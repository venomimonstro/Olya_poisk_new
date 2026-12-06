//go:build linux

package release

import (
 "bytes"
 "errors"
 "os"
 "path/filepath"
 "testing"
)

func TestInstallAtomic(t *testing.T){
 root:=t.TempDir();releases:=filepath.Join(root,"releases");current:=filepath.Join(root,"current")
 if e:=os.Mkdir(releases,0755);e!=nil{t.Fatal(e)}
 data,raw,sig,key:=bundle(t,"")
 ok:=func()error{return nil}
 m,e:=Install(releases,current,"release.zip","1.0.0",raw,sig,key,bytes.NewReader(data),ok)
 if e!=nil||m.Version!="1.0.0"{t.Fatal(m,e)}
 target,e:=os.Readlink(current);if e!=nil||target!=filepath.Join(releases,"1.0.0","payload"){t.Fatal(target,e)}
 st,e:=os.Stat(filepath.Join(current,"bin/oly-service"));if e!=nil||st.Mode().Perm()!=0555{t.Fatal(st,e)}
 st,e=os.Stat(filepath.Join(releases,"1.0.0","bundle.zip"));if e!=nil||st.Mode().Perm()!=0600{t.Fatal(st,e)}
 if _,e=Install(releases,current,"release.zip","1.0.0",raw,sig,key,bytes.NewReader(data),ok);e==nil{t.Fatal("overwrite accepted")}
 if _,e=Install(releases,current,"release.zip","1.1.0",raw,sig,key,bytes.NewReader(data),ok);e==nil{t.Fatal("downgrade accepted")}
 got,e:=os.Readlink(current);if e!=nil||got!=target{t.Fatal("current changed",got,e)}
}

func TestInstallRefusesUnsafeActivation(t *testing.T){
 for _,mode:=range []string{"existing directory","busy","busy after prepare","tampered"}{t.Run(mode,func(t *testing.T){
  root:=t.TempDir();releases:=filepath.Join(root,"releases");current:=filepath.Join(root,"current")
  if e:=os.Mkdir(releases,0755);e!=nil{t.Fatal(e)}
  data,raw,sig,key:=bundle(t,"")
  if mode=="existing directory"{if e:=os.Mkdir(current,0755);e!=nil{t.Fatal(e)}}
  if mode=="tampered"{data[0]^=1}
  calls:=0
  _,e:=Install(releases,current,"release.zip","1.0.0",raw,sig,key,bytes.NewReader(data),func()error{calls++;if mode=="busy"||mode=="busy after prepare"&&calls==2{return errors.New("service active")};return nil})
  if e==nil{t.Fatal("unsafe install accepted")}
  if mode=="existing directory"{st,e:=os.Lstat(current);if e!=nil||!st.IsDir(){t.Fatal("unmanaged path changed")}}else if _,e=os.Lstat(current);!errors.Is(e,os.ErrNotExist){t.Fatal("current unexpectedly created")}
  _,e=os.Stat(filepath.Join(releases,"1.0.0"))
  if (e==nil)!=(mode=="busy after prepare"){t.Fatal("unexpected prepared directory",e)}
 })}
}
