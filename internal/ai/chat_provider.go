package ai

import(
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "sort"
 "strings"
 "unicode/utf8"
 "time"
 "math/big"
 "strconv"
 "regexp"

 "github.com/venomimonstro/Olya_poisk_new/internal/strictjson"
)

type ChatMessage struct{Role string `json:"role"`; Content string `json:"content"`}

// Models checks connectivity and returns provider model IDs. It does not
// submit a paid completion or expose the key to the browser.
func(p *Polza) Models(ctx context.Context)([]string,error){
 req,e:=http.NewRequestWithContext(ctx,"GET","https://polza.ai/api/v1/models",nil);if e!=nil{return nil,e}
 req.Header.Set("Authorization","Bearer "+p.key)
 res,e:=p.http.Do(req);if e!=nil{return nil,errors.New("Polza AI: connection failed")};defer res.Body.Close()
 if res.StatusCode!=200{return nil,errors.New("Polza AI: model list rejected")}
 raw,e:=io.ReadAll(io.LimitReader(res.Body,(4<<20)+1));if e!=nil||len(raw)>4<<20{return nil,errors.New("Polza AI: model list limit")}
 var v struct{Data []struct{ID string `json:"id"`} `json:"data"`}
 if json.Unmarshal(raw,&v)!=nil||len(v.Data)==0||len(v.Data)>5000{return nil,errors.New("Polza AI: invalid model list")}
 seen:=map[string]bool{};out:=[]string{}
 for _,m:=range v.Data{if modelPattern.MatchString(m.ID)&&!seen[m.ID]{seen[m.ID]=true;out=append(out,m.ID)}}
 sort.Strings(out);if len(out)==0{return nil,errors.New("Polza AI: no models")};return out,nil
}
func(p *Polza) ChatComplete(ctx context.Context,system string,history []ChatMessage)(Completion,error){return p.ChatCompleteLimit(ctx,system,history,2000)}
func(p *Polza) ChatCompleteLimit(ctx context.Context,system string,history []ChatMessage,maxChars int)(Completion,error){
 if maxChars<100||maxChars>4000{return Completion{},ErrChatNotSent}
 if len(system)<1||len(system)>8192||!utf8.ValidString(system)||len(history)<1||len(history)>21||history[len(history)-1].Role!="user"{return Completion{},ErrChatNotSent}
 msgs:=[]ChatMessage{{Role:"system",Content:system}};total:=len(system)
 for i,m:=range history{
  expected:="user";if i%2==1{expected="assistant"}
  if m.Role!=expected||len(m.Content)<1||len(m.Content)>16384||!utf8.ValidString(m.Content){return Completion{},ErrChatNotSent}
  total+=len(m.Content);if total>32000{return Completion{},ErrChatNotSent};msgs=append(msgs,m)
 }
 body,e:=json.Marshal(map[string]any{"model":p.model,"stream":false,"max_tokens":(maxChars+3)/4*2,"messages":msgs});if e!=nil{return Completion{},ErrChatNotSent}
 req,e:=http.NewRequestWithContext(ctx,"POST",endpoint,bytes.NewReader(body));if e!=nil{return Completion{},ErrChatNotSent}
 req.Header.Set("Authorization","Bearer "+p.key);req.Header.Set("Content-Type","application/json")
 client:=*p.http;client.Timeout=110*time.Second
 res,e:=client.Do(req);if e!=nil{return Completion{},errors.New("Polza AI: connection failed")};defer res.Body.Close()
 if res.StatusCode!=200{
  pe:=&ProviderStatusError{Status:res.StatusCode}
  raw,e:=io.ReadAll(io.LimitReader(res.Body,32769))
  if e==nil&&len(raw)<=32768{pe.NoCharge,pe.PreflightRejected=terminalChatError(res.StatusCode,raw)}
  return Completion{},pe
 }
 raw,e:=io.ReadAll(io.LimitReader(res.Body,(256<<10)+1));if e!=nil||len(raw)>256<<10{return Completion{},ErrBudget}
 var v struct{
  Error json.RawMessage `json:"error"`
  Choices []struct{Finish string `json:"finish_reason"`;Message struct{Content string `json:"content"`} `json:"message"`} `json:"choices"`
  Usage *struct{Cost json.Number `json:"cost_rub"`;Alias json.Number `json:"cost"`} `json:"usage"`
 }
 if strictjson.ValidateObject(raw)!=nil||json.Unmarshal(raw,&v)!=nil||len(v.Error)>0&&string(v.Error)!="null"||v.Usage==nil{return Completion{},ErrBudget}
 n:=v.Usage.Cost;if n==""{n=v.Usage.Alias};cost,e:=chatCostMicro(n);if e!=nil{return Completion{},e}
 if v.Usage.Cost!=""&&v.Usage.Alias!=""{alias,e:=chatCostMicro(v.Usage.Alias);if e!=nil||alias!=cost{return Completion{},ErrBudget}}
 out:=Completion{CostMicro:cost}
 if len(v.Choices)==1&&(v.Choices[0].Finish=="stop"||v.Choices[0].Finish=="length")&&len(v.Choices[0].Message.Content)<=16384{out.Text=truncateChars(strings.TrimSpace(v.Choices[0].Message.Content),maxChars)}
 return out,nil
}

 // Balance validates authentication without generating a paid completion.
func(p *Polza) Balance(ctx context.Context)(string,error){
 req,e:=http.NewRequestWithContext(ctx,"GET","https://polza.ai/api/v2/balance",nil);if e!=nil{return "",e}
 req.Header.Set("Authorization","Bearer "+p.key)
 res,e:=p.http.Do(req);if e!=nil{return "",errors.New("Polza AI: connection failed")};defer res.Body.Close()
 if res.StatusCode!=200{return "",&ProviderStatusError{Status:res.StatusCode}}
 raw,e:=io.ReadAll(io.LimitReader(res.Body,32769));if e!=nil||len(raw)>32768{return "",ErrBudget}
 var v struct{Available string `json:"available"`}
 if strictjson.ValidateObject(raw)!=nil||json.Unmarshal(raw,&v)!=nil{return "",ErrBudget}
 if _,e=chatCostMicro(json.Number(v.Available));e!=nil{return "",ErrBudget}
 return v.Available,nil
}

func truncateChars(s string,n int)string{r:=[]rune(s);if len(r)>n{return string(r[:n])};return s}

// Completed documented provider errors are not billed; interrupted transport is uncertain.
func terminalChatError(status int,raw []byte)(bool,bool){
 var v struct{Trace string `json:"trace_id"`;Error struct{Code string `json:"code"`;Message string `json:"message"`;Trace string `json:"trace_id"`} `json:"error"`}
 if strictjson.ValidateObject(raw)!=nil||json.Unmarshal(raw,&v)!=nil{return false,false}
 if status==402&&v.Error.Code=="INSUFFICIENT_BALANCE"{return true,true}
 if v.Trace==""{v.Trace=v.Error.Trace}
 if len(v.Trace)<8||len(v.Trace)>128||v.Error.Message==""||!providerErrorCode.MatchString(v.Error.Code){return false,false}
 switch status{case 400,401,402,403,404,408,413,429,500,502,503:return true,status==402}
 return false,false
}
var providerErrorCode=regexp.MustCompile("^[A-Z][A-Z0-9_]{1,63}$")
var decimalCost=regexp.MustCompile(`^[0-9]+(?:\.[0-9]+)?(?:[eE][+-]?[0-9]{1,2})?$`)
func chatCostMicro(n json.Number)(int64,error){
 s:=string(n);if len(s)>32||!decimalCost.MatchString(s){return 0,ErrBudget}
 if i:=strings.IndexAny(s,"eE");i>=0{v,e:=strconv.Atoi(s[i+1:]);if e!=nil||v < -18||v>18{return 0,ErrBudget}}
 r,ok:=new(big.Rat).SetString(s);if !ok||r.Sign()<0{return 0,ErrBudget}
 r.Mul(r,big.NewRat(1000000,1));q,rem:=new(big.Int),new(big.Int)
 q.QuoRem(r.Num(),r.Denom(),rem);if rem.Sign()!=0{q.Add(q,big.NewInt(1))}
 if !q.IsInt64()||q.Int64()>1000000000000{return 0,ErrBudget};return q.Int64(),nil
}
