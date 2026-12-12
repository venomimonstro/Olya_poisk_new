package ai
import("context";"encoding/json";"fmt";"io";"net/http";"sort";"strconv";"math";"strings")
type ModelPrice struct{ID,Name,Input,Output,Estimate string; Context,MaxOutput int}
func priceValue(raw json.RawMessage)(float64,bool){
 s:=strings.Trim(string(raw),"\"");v,e:=strconv.ParseFloat(s,64);return v,e==nil&&!math.IsNaN(v)&&!math.IsInf(v,0)&&v>=0&&v<=1000000000
}
func(p *Polza) Catalog(ctx context.Context)([]ModelPrice,error){return fetchCatalog(ctx,p.http,p.key)}
// Public model metadata is available without a paid completion or API key.
func PublicCatalog(ctx context.Context)([]ModelPrice,error){c:=newPolzaHTTP();defer c.CloseIdleConnections();return fetchCatalog(ctx,c,"")}
func fetchCatalog(ctx context.Context,c *http.Client,key string)([]ModelPrice,error){
 req,e:=http.NewRequestWithContext(ctx,"GET","https://polza.ai/api/v1/models?type=chat",nil);if e!=nil{return nil,e};if key!=""{req.Header.Set("Authorization","Bearer "+key)}
 res,e:=c.Do(req);if e!=nil{return nil,e};defer res.Body.Close();if res.StatusCode!=200{return nil,&ProviderStatusError{Status:res.StatusCode}}
 raw,e:=io.ReadAll(io.LimitReader(res.Body,(8<<20)+1));if e!=nil||len(raw)>8<<20{return nil,ErrBudget}
 return parseCatalog(raw)
}
func parseCatalog(raw []byte)([]ModelPrice,error){
 var v struct{Data []struct{ID,Name,Type string; Top struct{Context int `json:"context_length"`;MaxOutput int `json:"max_completion_tokens"`; Pricing struct{Currency string; Prompt json.RawMessage `json:"prompt_per_million"`; Completion json.RawMessage `json:"completion_per_million"`} `json:"pricing"`} `json:"top_provider"`} `json:"data"`}
 if json.Unmarshal(raw,&v)!=nil||len(v.Data)>5000{return nil,ErrBudget}
 out:=[]ModelPrice{};seen:=map[string]bool{}
 for _,m:=range v.Data{if m.Type!="chat"||!modelPattern.MatchString(m.ID)||seen[m.ID]{continue};seen[m.ID]=true
  row:=ModelPrice{ID:m.ID,Name:m.Name,Input:"—",Output:"—",Estimate:"нет цены"}
  if strings.TrimSpace(row.Name)==""||len(row.Name)>200{row.Name=m.ID};if m.Top.Context>0&&m.Top.Context<=100000000{row.Context=m.Top.Context};if m.Top.MaxOutput>0&&m.Top.MaxOutput<=100000000{row.MaxOutput=m.Top.MaxOutput}
  a,ok:=priceValue(m.Top.Pricing.Prompt);b,yes:=priceValue(m.Top.Pricing.Completion)
  if m.Top.Pricing.Currency=="RUB"&&ok&&yes{row.Input=fmt.Sprintf("%.4f",a);row.Output=fmt.Sprintf("%.4f",b);row.Estimate=fmt.Sprintf("≈ %.4f ₽ вход / %.4f ₽ выход",a*0.0005,b*0.0005)}
  out=append(out,row)
 };sort.Slice(out,func(i,j int)bool{return out[i].ID<out[j].ID});if len(out)==0{return nil,ErrBudget};return out,nil
}
