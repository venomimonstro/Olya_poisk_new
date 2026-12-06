package discovery

import(
 "bufio"
 "encoding/json"
 "errors"
 "io"
 "strings"
 "github.com/venomimonstro/Olya_poisk_new/internal/registry"
)
const MaxSeeds=1000
type Seed struct{OriginID int64 `json:"origin_id"`;URL string `json:"url"`;Priority int `json:"priority"`}
func ReadSeeds(r io.Reader)([]Seed,error){
 lr:=&io.LimitedReader{R:r,N:(4<<20)+1}
 sc:=bufio.NewScanner(lr);sc.Buffer(make([]byte,8192),16384)
 rows:=make([]Seed,0,MaxSeeds)
 for sc.Scan(){
  if len(rows)>=MaxSeeds||lr.N<=0{return nil,errors.New("seed batch limit")}
  d:=json.NewDecoder(strings.NewReader(sc.Text()));d.DisallowUnknownFields()
  var s Seed;var extra any
  if d.Decode(&s)!=nil||d.Decode(&extra)!=io.EOF||s.OriginID<=0||s.Priority<0||s.Priority>1000{return nil,errors.New("invalid seed")}
  n,e:=registry.Normalize(s.URL);if e!=nil||n!=s.URL{return nil,errors.New("seed URL must be normalized")}
  rows=append(rows,s)
 }
 if e:=sc.Err();e!=nil{return nil,e}
 if lr.N<=0||len(rows)==0{return nil,errors.New("invalid seed batch size")};return rows,nil
}
