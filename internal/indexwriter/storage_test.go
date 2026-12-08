package indexwriter

import("context";"crypto/sha256";"encoding/hex";"testing";"bytes";"sort")
type scrubReader []ContentBlock
func(r scrubReader) Contents(context.Context,[]byte,int)([]ContentBlock,error){return r,nil}
type scrubCodec struct{}
func(scrubCodec) Encode(v []byte)([]byte,error){return v,nil}
func(scrubCodec) Decode(v []byte,_ int)([]byte,error){return v,nil}
func TestScrubReportsCorruptionAndReferences(t *testing.T){
 good,bad:=[]byte("content"),[]byte("other")
 a,b:=sha256.Sum256(good),sha256.Sum256(bad)
 rows:=scrubReader{{Digest:a[:],Frame:good,Size:len(good),Refs:1},{Digest:b[:],Frame:[]byte("wrong"),Size:len(bad),Refs:0}}
 sort.Slice(rows,func(i,j int)bool{return bytes.Compare(rows[i].Digest,rows[j].Digest)<0})
 got,e:=ScrubPage(context.Background(),rows,scrubCodec{},nil,2)
 if e!=nil||got.Checked!=2||got.Corrupt!=1||got.Unreferenced!=1||len(got.CorruptDigests)!=1||got.CorruptDigests[0]!=hex.EncodeToString(b[:])||got.After!=hex.EncodeToString(rows[1].Digest){t.Fatal(got,e)}
 if _,e=ScrubPage(context.Background(),rows,scrubCodec{},rows[0].Digest,2);e==nil{t.Fatal("non-advancing cursor accepted")}
}
