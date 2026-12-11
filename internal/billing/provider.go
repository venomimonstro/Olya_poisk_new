package billing

import (
 "github.com/venomimonstro/Olya_poisk_new/internal/strictjson"
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net"
 "net/http"
 "net/url"
 "regexp"
 "strconv"
 "strings"
 "time"
)
var ErrInvalid=errors.New("invalid payment configuration or observation")
var paymentID=regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)
var shopID=regexp.MustCompile(`^[0-9]{1,20}$`)
type Order struct{ID,Project,Product,State,Provider string;Limit,Amount,Refunded int;Created time.Time}
type Money struct{Value string `json:"value"`;Currency string `json:"currency"`}
type Payment struct{
 ID string `json:"id"`; Status string `json:"status"`; Paid bool `json:"paid"`; Test *bool `json:"test"`
 Amount Money `json:"amount"`; Refunded *Money `json:"refunded_amount"`
 Metadata map[string]string `json:"metadata"`
 Recipient struct{AccountID string `json:"account_id"`} `json:"recipient"`
 Confirmation struct{Type string `json:"type"`;URL string `json:"confirmation_url"`} `json:"confirmation"`
}
type Client struct{http *http.Client;shop,secret,returnURL string}
func NewClient(shop,secret,returnURL,proxy string)(*Client,error){
 if !shopID.MatchString(shop)||len(secret)<10||len(secret)>512||strings.ContainsAny(secret,"\r\n\x00"){return nil,ErrInvalid}
 u,e:=url.Parse(returnURL);if e!=nil||u.Scheme!="https"||u.Hostname()==""||u.User!=nil||u.Path!="/workspace"||u.RawQuery!=""||u.Fragment!=""||u.ForceQuery{return nil,ErrInvalid}
 p,e:=url.Parse(proxy);if e!=nil||p.Scheme!="http"||p.User!=nil||p.Port()==""||p.Path!=""||p.RawQuery!=""||p.Fragment!=""||p.ForceQuery{return nil,ErrInvalid}
 ip:=net.ParseIP(p.Hostname());if ip==nil||!ip.IsLoopback(){return nil,ErrInvalid}
 tr:=&http.Transport{Proxy:http.ProxyURL(p),DialContext:(&net.Dialer{Timeout:2*time.Second}).DialContext,TLSHandshakeTimeout:3*time.Second,ResponseHeaderTimeout:4*time.Second,MaxResponseHeaderBytes:16<<10,MaxIdleConns:2,MaxIdleConnsPerHost:2,MaxConnsPerHost:2,IdleConnTimeout:30*time.Second}
 return &Client{http:&http.Client{Transport:tr,Timeout:6*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return http.ErrUseLastResponse}},shop:shop,secret:secret,returnURL:returnURL},nil
}
func(c *Client) request(ctx context.Context,method,path,idempotence string,body []byte)(Payment,error){
 var p Payment
 r,e:=http.NewRequestWithContext(ctx,method,"https://api.yookassa.ru/v3/payments"+path,bytes.NewReader(body));if e!=nil{return p,e}
 r.SetBasicAuth(c.shop,c.secret)
 if method=="POST"{r.Header.Set("Content-Type","application/json");r.Header.Set("Idempotence-Key",idempotence)}
 resp,e:=c.http.Do(r);if e!=nil{return p,errors.New("provider request failed")};defer resp.Body.Close()
 if resp.StatusCode!=200&&resp.StatusCode!=201{return p,errors.New("provider returned non-success")}
 raw,e:=io.ReadAll(io.LimitReader(resp.Body,(64<<10)+1));if e!=nil||len(raw)>64<<10||strictjson.ValidateObject(raw)!=nil||json.Unmarshal(raw,&p)!=nil{return Payment{},ErrInvalid}
 return p,nil
}
func(c *Client) Create(ctx context.Context,o Order)(Payment,error){
 if !paymentID.MatchString(o.ID)||o.Amount<100||o.Amount>10000000{return Payment{},ErrInvalid}
 returnURL:=c.returnURL+"?project="+o.Project;if o.Product=="ai_pro"{returnURL=strings.TrimSuffix(c.returnURL,"/workspace")+"/ai"}
 body,e:=json.Marshal(map[string]any{"amount":Money{fmt.Sprintf("%d.%02d",o.Amount/100,o.Amount%100),"RUB"},"capture":true,"confirmation":map[string]string{"type":"redirect","return_url":returnURL},"description":"AIONET "+o.Product+" / 30 days / "+o.ID,"metadata":map[string]string{"order_id":o.ID},"save_payment_method":false})
 if e!=nil{return Payment{},e};return c.request(ctx,"POST","",o.ID,body)
}
func(c *Client) Get(ctx context.Context,id string)(Payment,error){
 if !paymentID.MatchString(id){return Payment{},ErrInvalid};return c.request(ctx,"GET","/"+id,"",nil)
}
func minor(m Money)(int,error){
 if m.Currency!="RUB"||len(m.Value)>12{return 0,ErrInvalid}
 a,b,ok:=strings.Cut(m.Value,".");if !ok||len(b)!=2||a==""{return 0,ErrInvalid}
 for _,v:=range a+b{if v<'0'||v>'9'{return 0,ErrInvalid}}
 n,e:=strconv.Atoi(a+b);if e!=nil||n<0||n>10000000{return 0,ErrInvalid};return n,nil
}
func checkout(raw string)bool{
 if len(raw)>2048{return false}
 u,e:=url.Parse(raw);if e!=nil||u.Scheme!="https"||u.User!=nil||u.Port()!=""||u.Hostname()==""||u.Fragment!=""{return false}
 h:=strings.ToLower(u.Hostname())
 return h=="yoomoney.ru"||strings.HasSuffix(h,".yoomoney.ru")||h=="yookassa.ru"||strings.HasSuffix(h,".yookassa.ru")
}
func(c *Client) Validate(o Order,p Payment)(int,error){
 amount,e:=minor(p.Amount)
 if e!=nil||amount!=o.Amount||!paymentID.MatchString(p.ID)||o.Provider!=""&&o.Provider!=p.ID||p.Test==nil||*p.Test||p.Recipient.AccountID!=c.shop||p.Metadata["order_id"]!=o.ID{return 0,ErrInvalid}
 refunded:=0
 if p.Refunded!=nil{refunded,e=minor(*p.Refunded);if e!=nil||refunded>amount{return 0,ErrInvalid}}
 if refunded<o.Refunded{return 0,ErrInvalid}
 switch p.Status{
 case "pending":if p.Paid||p.Confirmation.Type!="redirect"||!checkout(p.Confirmation.URL)||refunded!=0{return 0,ErrInvalid}
 case "succeeded":if !p.Paid{return 0,ErrInvalid}
 case "canceled":if p.Paid||refunded!=0{return 0,ErrInvalid}
 default:return 0,ErrInvalid
 }
 return refunded,nil
}
