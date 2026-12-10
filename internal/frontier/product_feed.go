package frontier

import (
 "context"
 "database/sql"
 "encoding/json"

 "github.com/venomimonstro/Olya_poisk_new/internal/crawlrun"
 "github.com/venomimonstro/Olya_poisk_new/internal/sitemap"
)

// Called inside CompleteSitemap's verified lease/capacity transaction, only
// after a complete merchant feed parse. A successful empty feed clears the
// old snapshot; partial parser failures never replace it.
func replaceProductOffers(ctx context.Context,tx *sql.Tx,l crawlrun.Lease,offers []sitemap.ProductOffer)error{
 if tx==nil||l.ID<1||l.OriginID<1||len(offers)>sitemap.MaxFeedOffers{return ErrLease}
 if _,e:=tx.ExecContext(ctx,"DELETE FROM crawl.product_offers WHERE feed_job_id=$1 AND origin_id=$2",l.ID,l.OriginID);e!=nil{return e}
 if len(offers)==0{return nil}
 raw,e:=json.Marshal(offers);if e!=nil||len(raw)>8<<20{return ErrLease}
 _,e=tx.ExecContext(ctx,`INSERT INTO crawl.product_offers(feed_job_id,origin_id,url_hash,url,title,brand_model,price,currency,availability,picture)
 SELECT $1,$2,sha256(convert_to(v.url,'UTF8')),v.url,v.title,v.brand_model,nullif(v.price,'')::numeric,v.currency,v.availability,v.picture
 FROM jsonb_to_recordset($3::jsonb) AS v(url text,title text,brand_model text,price text,currency text,availability text,picture text)`,l.ID,l.OriginID,string(raw))
 return e
}
// Prefer not-yet-known available product URLs. Existing ones do not consume
// the 32 discovery slots. Retained and pending caps are still authoritative.
func admitFeedPages(ctx context.Context,tx *sql.Tx,l crawlrun.Lease,origin string,offers []sitemap.ProductOffer)(int,error){
 if tx==nil||len(offers)>sitemap.MaxFeedOffers{return 0,ErrLease}
 var candidates []string
 for _,v:=range offers{if v.Availability!="no"{actual,e:=originOf(v.URL);if e!=nil||actual!=origin{return 0,ErrLease};candidates=append(candidates,v.URL)}}
 if len(candidates)==0{return 0,nil}
 raw,e:=json.Marshal(candidates);if e!=nil||len(raw)>2<<20{return 0,ErrLease}
 rows,e:=tx.QueryContext(ctx,`SELECT u.value FROM jsonb_array_elements_text($2::jsonb) WITH ORDINALITY AS u(value,pos)
 WHERE NOT EXISTS(SELECT 1 FROM crawl.jobs j WHERE j.origin_id=$1 AND j.url_hash=sha256(convert_to(u.value,'UTF8')))
 AND NOT EXISTS(SELECT 1 FROM corpus.documents d WHERE d.origin_id=$1 AND d.url_hash=sha256(convert_to(u.value,'UTF8')) AND (NOT d.allowed OR d.url<>u.value))
 ORDER BY u.pos LIMIT $3`,l.OriginID,string(raw),sitemap.MaxFeedPages)
 if e!=nil{return 0,e}
 var fresh []string
 for rows.Next(){var v string;if e=rows.Scan(&v);e!=nil{rows.Close();return 0,e};fresh=append(fresh,v)}
 e=rows.Err();rows.Close();if e!=nil{return 0,e}
 inserted:=0
 for i:=0;i<len(fresh);i+=12{end:=i+12;if end>len(fresh){end=len(fresh)}
  n,e:=admitPagesBatch(ctx,tx,l.OriginID,origin,fresh[i:end]);if e!=nil{return 0,e};inserted+=n
 }
 return inserted,nil
}
