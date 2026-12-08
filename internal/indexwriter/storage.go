package indexwriter

import (
 "bytes"
 "context"
 "database/sql"
 "encoding/hex"
 "errors"
 "math"
 "strings"

 "github.com/venomimonstro/Olya_poisk_new/internal/contentcodec"
)

type StorageRelation struct{
 Name string `json:"name"`
 HeapBytes int64 `json:"heap_bytes"`
 TotalBytes int64 `json:"total_bytes"`
}
type StorageCounts struct{
 Published,Documents,Revisions,Contents,RawBytes,PayloadBytes,Jobs,Outbox int64
}
type StorageReport struct{
 Relations []StorageRelation `json:"relations"`
 Counts StorageCounts `json:"counts"`
 PostgresBytes int64 `json:"postgres_bytes"`
 PostgresBytesPerPublished *float64 `json:"postgres_bytes_per_published,omitempty"`
 CompleteCorpusFootprint bool `json:"complete_corpus_footprint"`
}
// StorageInventory returns exact relation sizes (heap, indexes, TOAST) and
// count snapshot. Concurrent writes can change physical sizes independently.
// No Manticore, WAL, database-wide overhead, backups or OS are included.
func StorageInventory(ctx context.Context,db *sql.DB)(StorageReport,error){
 var out StorageReport
 if db==nil{return out,errors.New("missing storage reader")}
 tx,e:=db.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelRepeatableRead,ReadOnly:true})
 if e!=nil{return out,e};defer tx.Rollback()
 rows,e:=tx.QueryContext(ctx,"SELECT relation_name,heap_bytes,total_bytes FROM corpus.storage_relations()")
 if e!=nil{return out,e}
 last:=""
 for rows.Next(){
  var r StorageRelation
  if e=rows.Scan(&r.Name,&r.HeapBytes,&r.TotalBytes);e!=nil{rows.Close();return StorageReport{},e}
  if r.Name<=last||!(strings.HasPrefix(r.Name,"corpus.")||strings.HasPrefix(r.Name,"crawl."))||r.HeapBytes<0||r.TotalBytes<r.HeapBytes||r.TotalBytes>math.MaxInt64-out.PostgresBytes||len(out.Relations)>=256{rows.Close();return StorageReport{},errors.New("invalid relation inventory")}
  out.Relations=append(out.Relations,r);out.PostgresBytes+=r.TotalBytes;last=r.Name
 }
 e=rows.Err();rows.Close();if e!=nil{return StorageReport{},e}
 c:=&out.Counts
 e=tx.QueryRowContext(ctx,"SELECT published,documents,revisions,contents,raw_bytes,payload_bytes,jobs,outbox FROM corpus.storage_counts()").Scan(&c.Published,&c.Documents,&c.Revisions,&c.Contents,&c.RawBytes,&c.PayloadBytes,&c.Jobs,&c.Outbox)
 if e!=nil{return StorageReport{},e}
 if len(out.Relations)==0||c.Published<0||c.Documents<c.Published||c.Revisions<c.Published||c.Contents<0||c.RawBytes<0||c.PayloadBytes<0||c.Jobs<0||c.Outbox<0{return StorageReport{},errors.New("invalid storage inventory")}
 if c.Published>0{v:=float64(out.PostgresBytes)/float64(c.Published);out.PostgresBytesPerPublished=&v}
 if e=tx.Commit();e!=nil{return StorageReport{},e}
 return out,nil
}

type ContentBlock struct{Digest,Frame []byte;Size int;Refs int64}
type ScrubReport struct{
 After string `json:"after"`
 Checked,Corrupt,Unreferenced int
 RawBytes,PayloadBytes int64
 CorruptDigests []string `json:"corrupt_digests"`
}
type ContentReader interface{Contents(context.Context,[]byte,int)([]ContentBlock,error)}
func(p GCPostgres) Contents(ctx context.Context,after []byte,limit int)([]ContentBlock,error){
 if p.DB==nil||len(after)!=0&&len(after)!=32||limit<1||limit>50{return nil,errors.New("invalid scrub request")}
 if after==nil{after=[]byte{}}
 rows,e:=p.DB.QueryContext(ctx,"SELECT digest,raw_size,frame,refs FROM corpus.scrub_contents($1,$2)",after,limit);if e!=nil{return nil,e};defer rows.Close()
 out:=make([]ContentBlock,0,limit)
 for rows.Next(){var b ContentBlock;if e=rows.Scan(&b.Digest,&b.Size,&b.Frame,&b.Refs);e!=nil{return nil,e};if len(out)>=limit||len(b.Frame)>contentcodec.MaxEncoded{return nil,errors.New("invalid content page")};out=append(out,b)}
 return out,rows.Err()
}
func ScrubPage(ctx context.Context,reader ContentReader,c contentcodec.Codec,after []byte,limit int)(ScrubReport,error){
 out:=ScrubReport{After:hex.EncodeToString(after),CorruptDigests:[]string{}}
 if reader==nil||c==nil||len(after)!=0&&len(after)!=32||limit<1||limit>50{return out,errors.New("invalid scrub options")}
 blocks,e:=reader.Contents(ctx,after,limit);if e!=nil{return out,e}
 if len(blocks)>limit{return out,errors.New("oversized scrub page")}
 last:=after
 for _,b:=range blocks{
  if len(b.Digest)!=32||bytes.Compare(b.Digest,last)<=0||b.Refs<0||b.Size<1||b.Size>contentcodec.MaxRaw||len(b.Frame)<1||len(b.Frame)>contentcodec.MaxEncoded{return out,errors.New("invalid scrub cursor or row")}
  last=b.Digest
 }
 for _,b:=range blocks{
  if e=ctx.Err();e!=nil{return out,e}
  if _,e=contentcodec.Verify(c,b.Frame,b.Size,b.Digest);e!=nil{out.Corrupt++;out.CorruptDigests=append(out.CorruptDigests,hex.EncodeToString(b.Digest))}
  if b.Refs==0{out.Unreferenced++}
  out.Checked++;out.RawBytes+=int64(b.Size);out.PayloadBytes+=int64(len(b.Frame));out.After=hex.EncodeToString(b.Digest)
 }
 return out,nil
}
