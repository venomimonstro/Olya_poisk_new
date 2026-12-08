package indexwriter

import (
 "github.com/venomimonstro/Olya_poisk_new/internal/indexcontract"
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "io"
 "net"
 "net/http"
 "net/url"
 "strings"
 "time"
)

type Manticore struct{base,user,password string; client *http.Client}
func NewManticore(endpoint,user,password string)(*Manticore,error){
 u,e:=url.Parse(endpoint)
 if e!=nil||u.Scheme!="http"||u.User!=nil||u.RawQuery!=""||u.Fragment!=""||u.ForceQuery||(u.Path!=""&&u.Path!="/")||user==""||password==""{return nil,errors.New("invalid index writer endpoint")}
 ip:=net.ParseIP(u.Hostname());if ip==nil||!ip.IsLoopback()||u.Port()==""{return nil,errors.New("writer requires literal loopback endpoint")}
 tr:=&http.Transport{Proxy:nil,DialContext:(&net.Dialer{Timeout:time.Second}).DialContext,MaxIdleConns:2,MaxIdleConnsPerHost:2,MaxConnsPerHost:2,IdleConnTimeout:30*time.Second,MaxResponseHeaderBytes:64<<10}
 return &Manticore{strings.TrimRight(endpoint,"/"),user,password,&http.Client{Transport:tr,Timeout:3*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}},nil
}
func(m *Manticore) request(ctx context.Context,path string,payload any,out any)error{
 raw,e:=json.Marshal(payload);if e!=nil{return e}
 req,e:=http.NewRequestWithContext(ctx,http.MethodPost,m.base+path,bytes.NewReader(raw));if e!=nil{return e}
 req.SetBasicAuth(m.user,m.password);req.Header.Set("Content-Type","application/json")
 res,e:=m.client.Do(req);if e!=nil{return e};defer res.Body.Close()
 if res.StatusCode<200||res.StatusCode>=300{return errors.New("index HTTP failure")}
 const limit=128<<10
 raw,e=io.ReadAll(io.LimitReader(res.Body,limit+1));if e!=nil||len(raw)>limit{return errors.New("invalid index response size")}
 return json.Unmarshal(raw,out)
}
func bad(v json.RawMessage)bool{s:=strings.TrimSpace(string(v));return s!=""&&s!="null"&&s!="\"\""&&s!="false"}
func(m *Manticore) WriteVerified(ctx context.Context,r Record)error{
 if r.RevisionID<=0||r.DocumentID<=0||r.SiteID<=0||len(r.Digest)!=64||len(r.Body)==0||len(r.Body)>128<<10||len(r.Title)>8192||len(r.Snippet)>2048||len(r.Headings)>8192||len(r.URL)>4096{return errors.New("invalid index record")}
 doc:=map[string]any{"document_id":r.DocumentID,"site_id":r.SiteID,"host":r.Host,"active_hint":1,"revision_digest":r.Digest,"title":r.Title,"headings":r.Headings,"body":r.Body,"url":r.URL,"snippet":r.Snippet}
 var ack struct{Table string `json:"table"`; ID int64 `json:"id"`; Result string `json:"result"`; Error json.RawMessage `json:"error"`; Warning json.RawMessage `json:"warning"`}
 if e:=m.request(ctx,"/replace",map[string]any{"table":"oly_web","id":r.RevisionID,"doc":doc},&ack);e!=nil{return e}
 if bad(ack.Error)||bad(ack.Warning)||ack.Table!="oly_web"||ack.ID!=r.RevisionID||(ack.Result!="created"&&ack.Result!="updated"){return errors.New("index write not acknowledged")}
 var check struct{
 Error json.RawMessage `json:"error"`
 Warning json.RawMessage `json:"warning"`
 TimedOut bool `json:"timed_out"`
 Hits *struct{Rows []struct{
  ID int64 `json:"_id"`
  Source struct{DocumentID int64 `json:"document_id"`; Digest string `json:"revision_digest"`; Active int `json:"active_hint"`} `json:"_source"`
 } `json:"hits"`} `json:"hits"`
 }
 payload:=map[string]any{"table":"oly_web","query":map[string]any{"equals":map[string]int64{"id":r.RevisionID}},"limit":1,"_source":[]string{"document_id","revision_digest","active_hint"},"options":map[string]int{"max_query_time":500}}
 if e:=m.request(ctx,"/search",payload,&check);e!=nil{return e}
 if bad(check.Error)||bad(check.Warning)||check.TimedOut||check.Hits==nil||len(check.Hits.Rows)!=1{return errors.New("index verification failed")}
 h:=check.Hits.Rows[0]
 if h.ID!=r.RevisionID||h.Source.DocumentID!=r.DocumentID||h.Source.Digest!=r.Digest||h.Source.Active!=1{return errors.New("index verification mismatch")}
 return nil
}

// Capabilities describes the baseline adapter family, not live verification.
func(m *Manticore) Capabilities()indexcontract.Capabilities{return indexcontract.ManticoreV1()}
