package archlab

import (
 "crypto/sha256"
 "encoding/binary"
 "errors"
 "sort"
)

const segmentBlock = 128
const segmentHeader = 8
const segmentEntry = 16

// EncodeSegment writes a versioned, checksummed immutable postings segment.
// Each block has an absolute first delta and an independently seekable offset.
func EncodeSegment(ids []uint64) ([]byte, error) {
 if len(ids) > MaxPostings { return nil, errors.New("segment count") }
 n := (len(ids)+segmentBlock-1)/segmentBlock
 out := make([]byte, segmentHeader+n*segmentEntry)
 copy(out, "AIP1")
 binary.LittleEndian.PutUint32(out[4:],uint32(len(ids)))
 var last uint64
 for i:=0;i<n;i++ {
  end:=min((i+1)*segmentBlock,len(ids)); block:=ids[i*segmentBlock:end]
  if block[0]<=last { return nil,errors.New("segment order") }
  payload,err:=EncodePostings(block);if err!=nil{return nil,err}
  last=block[len(block)-1]; entry:=out[segmentHeader+i*segmentEntry:]
  binary.LittleEndian.PutUint64(entry,last)
  binary.LittleEndian.PutUint32(entry[8:],uint32(len(out)))
  binary.LittleEndian.PutUint32(entry[12:],uint32(len(payload)))
  out=append(out,payload...)
 }
 sum:=sha256.Sum256(out);return append(out,sum[:]...),nil
}

type Segment struct { data []byte; count int }

// OpenSegment owns a copy and verifies every block before allowing reads.
// The checksum detects corruption, not malicious authorship.
func OpenSegment(raw []byte)(*Segment,error){
 if len(raw)<segmentHeader+sha256.Size || len(raw)>segmentHeader+((MaxPostings+segmentBlock-1)/segmentBlock)*segmentEntry+10*MaxPostings+sha256.Size {return nil,errors.New("segment size")}
 data:=append([]byte(nil),raw...);end:=len(data)-sha256.Size
 sum:=sha256.Sum256(data[:end]);if string(sum[:])!=string(data[end:])||string(data[:4])!="AIP1"{return nil,errors.New("segment checksum or version")}
 count:=int(binary.LittleEndian.Uint32(data[4:]));if count<0||count>MaxPostings{return nil,errors.New("segment count")}
 n:=(count+segmentBlock-1)/segmentBlock;pos:=segmentHeader+n*segmentEntry
 if pos>end{return nil,errors.New("segment table")}
 var last uint64
 s:=&Segment{data:data[:end],count:count}
 for i:=0;i<n;i++{
  maxID,off,size:=s.entry(i)
  if off!=pos||size<1||size>end-pos{return nil,errors.New("segment offset")}
  ids,err:=DecodePostings(data[off:off+size],min(segmentBlock,count-i*segmentBlock))
  if err!=nil||ids[0]<=last||ids[len(ids)-1]!=maxID{return nil,errors.New("segment block")}
  last=maxID;pos+=size
 }
 if pos!=end{return nil,errors.New("segment trailing bytes")};return s,nil
}
func(s *Segment) entry(i int)(uint64,int,int){e:=s.data[segmentHeader+i*segmentEntry:];return binary.LittleEndian.Uint64(e),int(binary.LittleEndian.Uint32(e[8:])),int(binary.LittleEndian.Uint32(e[12:]))}
func(s *Segment) Count()int{return s.count}
// Seek returns the first ID >= target; only one block is decoded per lookup.
func(s *Segment) Seek(target uint64)(uint64,bool){
 n:=(s.count+segmentBlock-1)/segmentBlock
 i:=sort.Search(n,func(i int)bool{v,_,_:=s.entry(i);return v>=target})
 if i==n{return 0,false};_,off,size:=s.entry(i)
 ids,err:=DecodePostings(s.data[off:off+size],min(segmentBlock,s.count-i*segmentBlock));if err!=nil{return 0,false}
 j:=sort.Search(len(ids),func(j int)bool{return ids[j]>=target});if j==len(ids){return 0,false};return ids[j],true
}
