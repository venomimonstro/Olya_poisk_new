package contentcodec

import (
 "bytes"
 "crypto/sha256"
 "errors"
 "unicode/utf8"
)

// Verify checks the durable content-addressed identity independently of the
// codec implementation. A correct length alone is not integrity evidence.
func Verify(c Codec, frame []byte, size int, digest []byte) ([]byte, error) {
 if c==nil || size<1 || size>MaxRaw || len(frame)<1 || len(frame)>MaxEncoded || len(digest)!=sha256.Size {
  return nil,errors.New("invalid content block")
 }
 raw,e:=c.Decode(frame,size)
 if e!=nil{return nil,e}
 sum:=sha256.Sum256(raw)
 if len(raw)!=size || !utf8.Valid(raw) || !bytes.Equal(sum[:],digest) {
  return nil,errors.New("content integrity check failed")
 }
 return raw,nil
}
