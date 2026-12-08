package archlab

import (
 "encoding/binary"
 "errors"
)

const MaxPostings = 1_000_000

// EncodePostings encodes strictly increasing positive IDs as canonical
// delta uvarints. Experimental segment payload, not a durable file format.
func EncodePostings(ids []uint64) ([]byte,error) {
 if len(ids)>MaxPostings{return nil,errors.New("posting limit")}
 out:=make([]byte,0,len(ids));var last uint64
 for _,id:=range ids{
  if id<=last{return nil,errors.New("unordered postings")}
  out=binary.AppendUvarint(out,id-last);last=id
 }
 return out,nil
}

func DecodePostings(data []byte,count int)([]uint64,error){
 if count<0||count>MaxPostings||len(data)>10*count||len(data)<count{return nil,errors.New("posting bounds")}
 out:=make([]uint64,0,count);var last uint64
 for len(data)>0{
  if len(out)==count{return nil,errors.New("trailing postings")}
  d,n:=binary.Uvarint(data)
  if n<=0||d==0||d>^uint64(0)-last||n>1&&data[n-1]==0{return nil,errors.New("invalid delta")}
  last+=d;out=append(out,last);data=data[n:]
 }
 if len(out)!=count{return nil,errors.New("posting count mismatch")}
 return out,nil
}
