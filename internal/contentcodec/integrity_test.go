package contentcodec

import (
 "bytes"
 "crypto/sha256"
 "testing"
)

type identityFrame struct{}
func(identityFrame) Encode(b []byte)([]byte,error){return b,nil}
func(identityFrame) Decode(b []byte,_ int)([]byte,error){return b,nil}
func TestVerifyContent(t *testing.T){
 raw:=[]byte("текст страницы")
 digest:=sha256.Sum256(raw)
 got,e:=Verify(identityFrame{},raw,len(raw),digest[:]);if e!=nil||!bytes.Equal(got,raw){t.Fatal(e)}
 corrupted:=append([]byte(nil),raw...);corrupted[len(corrupted)-1]^=1
 if _,e=Verify(identityFrame{},corrupted,len(raw),digest[:]);e==nil{t.Fatal("same-size corruption accepted")}
 if _,e=Verify(identityFrame{},raw,len(raw)-1,digest[:]);e==nil{t.Fatal("wrong length accepted")}
 invalid:=[]byte{255};h:=sha256.Sum256(invalid)
 if _,e=Verify(identityFrame{},invalid,1,h[:]);e==nil{t.Fatal("invalid UTF-8 accepted")}
 if _,e=Verify(nil,raw,len(raw),digest[:]);e==nil{t.Fatal("nil codec accepted")}
}
