package release

import (
 "crypto/ed25519"
 "errors"
 "io"
)

// Sign is for a trusted offline signer only. Verify the signed manifest
// against the full artifact before returning any detached signature.
func Sign(raw,seed []byte,minimum,filename string,artifact io.Reader)([]byte,ed25519.PublicKey,Manifest,error){
 if len(seed)!=ed25519.SeedSize||len(raw)<1||len(raw)>MaxManifest||artifact==nil{return nil,nil,Manifest{},errors.New("invalid signing input")}
 key:=ed25519.NewKeyFromSeed(seed)
 defer clear(key)
 public:=key.Public().(ed25519.PublicKey)
 sig:=ed25519.Sign(key,raw)
 m,e:=Verify(raw,sig,public,minimum,filename,artifact)
 if e!=nil{return nil,nil,Manifest{},e}
 return sig,public,m,nil
}
