package runtimecfg

import("os";"path/filepath";"testing")
func TestSecretPermissions(t *testing.T){
 p:=filepath.Join(t.TempDir(),"secret")
 if e:=os.WriteFile(p,[]byte("example\n"),0600);e!=nil{t.Fatal(e)}
 if s,e:=ReadSecret(p);e!=nil||s!="example"{t.Fatal(e)}
 if e:=os.Chmod(p,0644);e!=nil{t.Fatal(e)}
 if _,e:=ReadSecret(p);e==nil{t.Fatal("public secret accepted")}
 if e:=os.Chmod(p,0600);e!=nil{t.Fatal(e)}
 link:=p+".link";if e:=os.Symlink(p,link);e!=nil{t.Fatal(e)}
 if _,e:=ReadSecret(link);e==nil{t.Fatal("symlink accepted")}
}
func TestValidate(t *testing.T){
 c:=Config{Listen:"127.0.0.1:8080",IndexEndpoint:"http://127.0.0.1:9308",IndexUser:"reader",IndexPasswordFile:"/run/oly/index",PostgresDSNFile:"/run/oly/db",PostgresRole:"oly_reader",RegistryLimit:100000,Concurrency:6}
 if e:=c.Validate("search");e!=nil{t.Fatal(e)}
 c.Listen="0.0.0.0:8080";if e:=c.Validate("search");e==nil{t.Fatal("public listener")}
 c.Listen="";c.CompressionLevel=3;if e:=c.Validate("worker");e!=nil{t.Fatal(e)}
 c.PostgresRole="postgres";if e:=c.Validate("worker");e==nil{t.Fatal("admin role")}
}
