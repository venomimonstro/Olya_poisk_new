package indexwriter

import (
 "context"
 "encoding/json"
 "errors"
)

// Inspect distinguishes an explicit empty hit array from malformed or
// ambiguous engine responses. It never treats a timeout as a missing row.
func(m *Manticore) Inspect(ctx context.Context,id int64)(IndexState,error){
 if id<=0{return IndexState{},errors.New("invalid revision ID")}
 var check struct{
  Error json.RawMessage `json:"error"`
  Warning json.RawMessage `json:"warning"`
  TimedOut bool `json:"timed_out"`
  Hits *struct{Rows []struct{
   ID int64 `json:"_id"`
   Source *struct{DocumentID int64 `json:"document_id"`;Digest string `json:"revision_digest"`;Active int `json:"active_hint"`} `json:"_source"`
  } `json:"hits"`} `json:"hits"`
 }
 payload:=map[string]any{"table":"oly_web","query":map[string]any{"equals":map[string]int64{"id":id}},"limit":2,"_source":[]string{"document_id","revision_digest","active_hint"},"options":map[string]int{"max_query_time":500}}
 if e:=m.request(ctx,"/search",payload,&check);e!=nil{return IndexState{},e}
 if bad(check.Error)||bad(check.Warning)||check.TimedOut||check.Hits==nil||check.Hits.Rows==nil||len(check.Hits.Rows)>1{return IndexState{},errors.New("ambiguous index inspection")}
 if len(check.Hits.Rows)==0{return IndexState{},nil}
 h:=check.Hits.Rows[0];if h.ID!=id||h.Source==nil{return IndexState{},errors.New("invalid index hit")}
 return IndexState{true,h.Source.DocumentID,h.Source.Digest,h.Source.Active},nil
}

// DeleteVerified addresses exactly one immutable revision ID and verifies
// absence. No DELETE by query, SQL, TRUNCATE or OPTIMIZE is exposed.
func(m *Manticore) DeleteVerified(ctx context.Context,id int64)error{
 if id<=0{return errors.New("invalid revision ID")}
 var ack struct{Table string `json:"table"`;ID int64 `json:"id"`;Result string `json:"result"`;Error json.RawMessage `json:"error"`;Warning json.RawMessage `json:"warning"`}
 if e:=m.request(ctx,"/delete",map[string]any{"table":"oly_web","id":id},&ack);e!=nil{return e}
 if bad(ack.Error)||bad(ack.Warning)||ack.Table!="oly_web"||ack.ID!=id||(ack.Result!="deleted"&&ack.Result!="not_found"){return errors.New("index deletion not acknowledged")}
 got,e:=m.Inspect(ctx,id);if e!=nil{return e};if got.Found{return errors.New("deleted row still present")};return nil
}
