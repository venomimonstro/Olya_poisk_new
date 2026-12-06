package release

import (
 "bytes"
 "crypto/ed25519"
 "crypto/rand"
 "testing"
)

func TestSignVerifiedArtifact(t *testing.T){
 data,raw,_,_:=bundle(t,"")
 seed:=make([]byte,ed25519.SeedSize);if _,e:=rand.Read(seed);e!=nil{t.Fatal(e)}
 sig,pub,m,e:=Sign(raw,seed,"1.0.0","release.zip",bytes.NewReader(data))
 if e!=nil||m.Version!="1.0.0"||!ed25519.Verify(pub,raw,sig){t.Fatal(m,e)}
 if _,_,_,e=Sign(raw,seed,"1.1.0","release.zip",bytes.NewReader(data));e==nil{t.Fatal("downgrade signed")}
 data[0]^=1
 sig,pub,_,e=Sign(raw,seed,"1.0.0","release.zip",bytes.NewReader(data))
 if e==nil||sig!=nil||pub!=nil{t.Fatal("tampered artifact signed")}
}
