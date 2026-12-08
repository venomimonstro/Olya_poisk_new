package siterank

import (
 "context"
 "database/sql"
 "encoding/json"
 "errors"
)
func SaveDiagnostic(ctx context.Context,db *sql.DB,d Diagnostic)error{
 if db==nil{return errors.New("missing diagnostic writer")}
 if _,e:=RankingDocument(d);e!=nil{return e}
 raw,e:=json.Marshal(d.Scores);if e!=nil||len(raw)>4<<20{return errors.New("invalid diagnostic size")}
 var n int
 e=db.QueryRowContext(ctx,"SELECT corpus.save_siterank($1,$2,$3,$4::jsonb)",d.Version,d.ObservedAt,d.EvidenceSHA256,string(raw)).Scan(&n)
 if e!=nil||n!=len(d.Scores){return errors.New("rank snapshot storage rejected")}
 return nil
}
func CollectCoverage(ctx context.Context,db *sql.DB,limit int)(int,error){
 if db==nil||limit<1||limit>100{return 0,errors.New("invalid collection")}
 var n int;e:=db.QueryRowContext(ctx,"SELECT corpus.collect_coverage($1)",limit).Scan(&n)
 if e!=nil||n<0||n>limit{return 0,errors.New("coverage collection failed")};return n,nil
}
