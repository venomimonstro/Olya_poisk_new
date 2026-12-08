package ingest

import (
 "bytes"
 "context"
 "database/sql"
 "errors"

 "github.com/venomimonstro/Olya_poisk_new/internal/contentcodec"
)

// ensureContent reuses an existing verified CAS block without compression.
// It runs inside the fenced ingest transaction. A concurrent first insertion
// can win the unique key; always verify the actual stored block afterward.
// Never overwrite an existing block or merge document identity.
func ensureContent(ctx context.Context,tx *sql.Tx,c contentcodec.Codec,raw []byte,hash [32]byte,mayInsert bool)error{
 var size int
 var frame []byte
 const lookup="SELECT raw_size,payload FROM corpus.contents WHERE hash=$1"
 e:=tx.QueryRowContext(ctx,lookup,hash[:]).Scan(&size,&frame)
 if errors.Is(e,sql.ErrNoRows)&&mayInsert{
  frame,e=c.Encode(raw);if e!=nil{return e}
  decoded,e:=contentcodec.Verify(c,frame,len(raw),hash[:])
  if e!=nil||!bytes.Equal(decoded,raw){return errors.New("new CAS frame verification failed")}
  if _,e=tx.ExecContext(ctx,"INSERT INTO corpus.contents(hash,codec,raw_size,payload) VALUES($1,'zstd',$2,$3) ON CONFLICT(hash) DO NOTHING",hash[:],len(raw),frame);e!=nil{return e}
  e=tx.QueryRowContext(ctx,lookup,hash[:]).Scan(&size,&frame)
 }
 if e!=nil{return e}
 if size!=len(raw){return errors.New("CAS content length mismatch")}
 decoded,e:=contentcodec.Verify(c,frame,size,hash[:])
 if e!=nil||!bytes.Equal(decoded,raw){return errors.New("existing CAS block integrity failed")}
 return nil
}
