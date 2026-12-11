package search
import(
 "github.com/venomimonstro/Olya_poisk_new/internal/indexcontract"
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "io"
 "log"
 "net"
 "net/http"
 "net/url"
 "strings"
 "time"
 "unicode"
)
// Manticore is an isolated local read adapter; remote private/TLS transport is
// deliberately deferred until deployment network policy is verified.
type Manticore struct{endpoint,user,password string; client *http.Client}
func NewManticore(endpoint,user,password string)(*Manticore,error){
 u,e:=url.Parse(endpoint);if e!=nil||u.Scheme!="http"||u.User!=nil||u.RawQuery!=""||u.Fragment!=""||u.ForceQuery||(u.Path!=""&&u.Path!="/"){return nil,ErrUnavailable}
 ip:=net.ParseIP(u.Hostname());if ip==nil||!ip.IsLoopback()||u.Port()==""||user==""||password==""{return nil,ErrUnavailable}
 tr:=&http.Transport{Proxy:nil,DialContext:(&net.Dialer{Timeout:100*time.Millisecond}).DialContext,MaxIdleConns:8,MaxIdleConnsPerHost:8,MaxConnsPerHost:8,IdleConnTimeout:30*time.Second,MaxResponseHeaderBytes:64<<10}
 return &Manticore{strings.TrimRight(endpoint,"/")+"/search",user,password,&http.Client{Transport:tr,Timeout:150*time.Millisecond,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}}},nil
}
func clause(t Term)(map[string]any,error){
 if t.Text==""||len(t.Text)>1024{return nil,ErrQuery}
 for _,r:=range t.Text{if r!=' '&&!unicode.IsLetter(r)&&!unicode.IsDigit(r){return nil,ErrQuery}}
 if t.Exact{
  words:=strings.Fields(t.Text);if len(words)==0||len(words)>24||strings.Join(words," ")!=t.Text{return nil,ErrQuery}
  for _,word:=range words{if len([]rune(word))>64{return nil,ErrQuery}}
  // Construct MATCH syntax exclusively from validated tokens and fixed operators.
  // No raw user expression, field name, escape or wildcard reaches this path.
  expr:="="+words[0];if t.Phrase||len(words)>1{expr="=\""+strings.Join(words," ")+"\""}
  return map[string]any{"query_string":"@(title,headings,body) "+expr},nil
 }
 if t.Phrase{return map[string]any{"match_phrase":map[string]string{"title,headings,body":t.Text}},nil}
 return map[string]any{"match":map[string]any{"title,headings,body":map[string]string{"query":t.Text,"operator":"and"}}},nil
}
func(m *Manticore)Retrieve(ctx context.Context,terms,excluded []Term,site string,limit int)([]Hit,error){
 if len(terms)==0||len(terms)+len(excluded)>24||limit<1||limit>100||site!=""&&!validHost(site){return nil,ErrQuery}
 must:=[]any{map[string]any{"equals":map[string]int{"active_hint":1}}};not:=[]any{}
 for _,t:=range terms{q,e:=clause(t);if e!=nil{return nil,e};must=append(must,q)}
 for _,t:=range excluded{q,e:=clause(t);if e!=nil{return nil,e};not=append(not,q)}
 if site!=""{must=append(must,map[string]any{"equals":map[string]string{"host":site}})}
 b:=map[string]any{"must":must};if len(not)>0{b["must_not"]=not}
 payload:=map[string]any{"table":"oly_web","query":map[string]any{"bool":b},"limit":limit,"_source":[]string{"document_id","site_id","host","url","title","snippet"},"options":map[string]any{"max_query_time":100,"max_matches":1000,"field_weights":map[string]int{"title":16,"headings":10,"body":2}}}
 raw,e:=json.Marshal(payload);if e!=nil{return nil,e}
 req,e:=http.NewRequestWithContext(ctx,http.MethodPost,m.endpoint,bytes.NewReader(raw));if e!=nil{return nil,e};req.SetBasicAuth(m.user,m.password);req.Header.Set("Content-Type","application/json")
 res,e:=m.client.Do(req);if e!=nil{return nil,e};defer res.Body.Close();if res.StatusCode!=200{log.Printf("index HTTP status=%d",res.StatusCode);return nil,ErrUnavailable}
 const max=4<<20
 raw,e=io.ReadAll(io.LimitReader(res.Body,max+1));if e!=nil||len(raw)>max{return nil,ErrUnavailable}
 var r struct{Error json.RawMessage `json:"error"`;Warning json.RawMessage `json:"warning"`;TimedOut bool `json:"timed_out"`;Hits *struct{Rows []struct{ID json.Number `json:"_id"`;Source Hit `json:"_source"`} `json:"hits"`} `json:"hits"`}
 if e=json.Unmarshal(raw,&r);e!=nil||r.TimedOut||r.Hits==nil||r.Hits.Rows==nil||hasError(r.Error)||hasError(r.Warning)||len(r.Hits.Rows)>limit{log.Printf("index response rejected: timed_out=%t error_present=%t warning_present=%t decode_failed=%t",r.TimedOut,hasError(r.Error),hasError(r.Warning),e!=nil);return nil,errors.New("invalid or incomplete index response")}
 out:=make([]Hit,0,len(r.Hits.Rows));for _,row:=range r.Hits.Rows{id,e:=row.ID.Int64();if e!=nil||id<=0{return nil,ErrUnavailable};h:=row.Source;h.RevisionID=id;out=append(out,h)};return out,nil
}
func hasError(v json.RawMessage)bool{s:=strings.TrimSpace(string(v));return s!=""&&s!="null"&&s!="\"\""&&s!="false"}

// Capabilities describes the baseline adapter family, not live verification.
func(m *Manticore) Capabilities()indexcontract.Capabilities{return indexcontract.ManticoreV1()}
