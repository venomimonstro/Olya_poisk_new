// Package indexwriter connects the durable revision outbox to a derived index.
// All mutations of the index go through this service; the authoritative
// publication registry remains the final visibility check.
package indexwriter

import (
 "context"
 "crypto/rand"
 "crypto/sha256"
 "encoding/hex"
 "errors"
 "fmt"
 "net/url"
 "time"
 "unicode/utf8"

 "github.com/venomimonstro/Olya_poisk_new/internal/contentcodec"
 "github.com/venomimonstro/Olya_poisk_new/internal/registry"
)

var ErrLeaseLost=errors.New("index lease lost")

type Job struct {
 RevisionID,DocumentID,OriginID int64
 Token,URL,Title,Snippet,Headings string
 ContentHash,RevisionHash,Frame []byte
 RawSize,Attempts int
 Eligible bool
}

type Record struct {
 RevisionID,DocumentID,SiteID int64
 Host,URL,Title,Snippet,Body,Digest,Headings string
}

type Queue interface {
 Claim(context.Context,string)(*Job,error)
 Finish(context.Context,Job,bool)error
 Retry(context.Context,Job)error
}

type Index interface { WriteVerified(context.Context,Record)error }

type Worker struct { Queue Queue; Index Index; Codec contentcodec.Codec }

func token()(string,error){
 var b [16]byte
 if _,e:=rand.Read(b[:]);e!=nil{return "",e}
 b[6]=(b[6]&15)|64;b[8]=(b[8]&63)|128
 return fmt.Sprintf("%x-%x-%x-%x-%x",b[:4],b[4:6],b[6:8],b[8:10],b[10:]),nil
}
func record(j Job,codec contentcodec.Codec)(Record,error){
 if j.RevisionID<=0||j.DocumentID<=0||j.OriginID<=0||len(j.ContentHash)!=32||len(j.RevisionHash)!=32||j.RawSize<1||j.RawSize>contentcodec.MaxRaw||len(j.Frame)<1||len(j.Frame)>contentcodec.MaxEncoded||len(j.Title)>8192||len(j.Snippet)>2048||len(j.Headings)>8192{return Record{},errors.New("invalid stored revision")}
 n,e:=registry.Normalize(j.URL);if e!=nil||n!=j.URL{return Record{},errors.New("invalid stored URL")}
 u,e:=url.Parse(n);if e!=nil{return Record{},e}
 body,e:=codec.Decode(j.Frame,j.RawSize);if e!=nil{return Record{},e}
 sum:=sha256.Sum256(body)
 if len(body)!=j.RawSize||!utf8.Valid(body)||!utf8.ValidString(j.Title)||!utf8.ValidString(j.Snippet)||!utf8.ValidString(j.Headings)||hex.EncodeToString(sum[:])!=hex.EncodeToString(j.ContentHash){return Record{},errors.New("content integrity check failed")}
 // SiteID currently uses the origin ID. Replace with explicit verified site
 // grouping when the site registry is implemented; no cross-origin merge.
 return Record{j.RevisionID,j.DocumentID,j.OriginID,u.Hostname(),j.URL,j.Title,j.Snippet,string(body),hex.EncodeToString(j.RevisionHash),j.Headings},nil
}

// Step performs one bounded attempt. An ambiguous write is safe to retry
// using the same immutable revision ID. Never hold a SQL transaction open
// during an HTTP index operation. Run only one writer loop initially.
func(w Worker) Step(ctx context.Context)(bool,error){
 if w.Queue==nil||w.Index==nil||w.Codec==nil{return false,errors.New("index writer unavailable")}
 ctx,cancel:=context.WithTimeout(ctx,10*time.Second);defer cancel()
 id,e:=token();if e!=nil{return false,e}
 j,e:=w.Queue.Claim(ctx,id);if e!=nil{return false,e}
 if j==nil{
  if recoverer,ok:=w.Queue.(interface{RecoverExhausted(context.Context)(int64,error);RetireExhausted(context.Context)(int64,error)});ok{
   n,e:=recoverer.RecoverExhausted(ctx);if e!=nil||n>0{return n>0,e}
   n,e=recoverer.RetireExhausted(ctx);if e!=nil||n>0{return n>0,e}
  }
  if repair,ok:=w.Queue.(interface{RepairMissing(context.Context)(int64,error)});ok{n,e:=repair.RepairMissing(ctx);return n>0,e}
  return false,nil
 }
 if j.Token!=id{return true,ErrLeaseLost}
 if !j.Eligible{return true,w.Queue.Finish(ctx,*j,false)}
 r,e:=record(*j,w.Codec)
 if e==nil{e=w.Index.WriteVerified(ctx,r)}
 if e!=nil{
  // Preserve the lease on a canceled parent; expiration recovers it.
  if ctx.Err()!=nil{return true,e}
  return true,errors.Join(e,w.Queue.Retry(ctx,*j))
 }
 if e=ctx.Err();e!=nil{return true,e}
 return true,w.Queue.Finish(ctx,*j,true)
}
