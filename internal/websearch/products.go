package websearch

import(
 "net/http"
 "github.com/venomimonstro/Olya_poisk_new/internal/document"
 "net/url"
 "strconv"
 "time"
 "unicode/utf8"
 "github.com/venomimonstro/Olya_poisk_new/internal/search"
)
type productView struct{URL,Host,Title,Snippet,Price,Currency,Availability,Updated,Picture string}
func(h *Handler)SetProducts(s search.ProductSource){h.products=s}
func productPageURL(q string,n int,region string)string{
 v:=url.Values{"type":{"products"}};if q!=""{v.Set("q",q)};if n>1{v.Set("page",strconv.Itoa(n))};if region!=""{v.Set("region",region)};return "/search?"+v.Encode()
}
func shortProductText(s string,max int)string{if utf8.RuneCountInString(s)<=max{return s};return string([]rune(s)[:max])+"…"}
func productViews(cards []search.ProductCard)[]productView{
 out:=make([]productView,0,len(cards));for _,c:=range cards{
  currency:=c.Currency;if currency=="RUB"{currency="₽"}
  out=append(out,productView{c.URL,c.Host,shortProductText(c.Title,180),shortProductText(c.Snippet,200),c.Price,currency,c.Availability,c.Updated,document.ImageURL(c.Picture,c.URL)})
 };return out
}
func(h *Handler)serveProducts(w http.ResponseWriter,r *http.Request,p page,started time.Time){
 cards,e:=h.products.Find(r.Context(),p.Query,p.Region,search.PageSize*search.MaxPages)
 if e!=nil{p.Message="Товарный поиск временно недоступен.";h.render(w,503,p);return}
 if len(cards)>search.PageSize*search.MaxPages{p.Message="Товарный поиск временно недоступен.";h.render(w,503,p);return}
 p.Pages=pageLinks(p.Query,p.Region,true,p.Number,(len(cards)+search.PageSize-1)/search.PageSize)
 start:=(p.Number-1)*search.PageSize;end:=start+search.PageSize
 if end>len(cards){end=len(cards)}
 if start<end{p.ProductCards=productViews(cards[start:end])}else{p.Message="В текущем индексе нет подходящих товарных карточек."}
 if p.Number>1{p.Previous=productPageURL(p.Query,p.Number-1,p.Region)}
 if end<len(cards)&&p.Number<search.MaxPages{p.Next=productPageURL(p.Query,p.Number+1,p.Region)}
 p.SearchTime=strconv.FormatFloat(time.Since(started).Seconds(),'f',3,64)
 h.render(w,200,p)
}
