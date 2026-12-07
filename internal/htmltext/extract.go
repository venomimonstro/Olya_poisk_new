// Package htmltext extracts bounded text and indexing directives using the
// maintained HTML5 tokenizer. It never executes script or resolves resources.
package htmltext

import (
 "bytes"
 "errors"
 "io"
 "mime"
 "net/http"
 "net/url"
 "strings"
 "unicode"
 "unicode/utf8"

 "golang.org/x/net/html"
 "github.com/venomimonstro/Olya_poisk_new/internal/document"
 "github.com/venomimonstro/Olya_poisk_new/internal/registry"
)

const MaxHTML=2<<20
const MaxTokens=200000
const MaxLinks=256

type Result struct{
 Input document.Input
 Links []string
 Canonical string
 Restricted bool
 NoFollow bool
}
func directives(s string)(restricted,nofollow bool){
 for _,w:=range strings.FieldsFunc(strings.ToLower(s),func(r rune)bool{return unicode.IsSpace(r)||r==','||r==':'||r==';'}){
  switch w{
  case "none":restricted=true;nofollow=true
  case "noindex","nosnippet","noarchive","noai","noimageai","unavailable_after","max-snippet":restricted=true
  case "nofollow":nofollow=true
  }
 }
 return
}
func attr(t html.Token,key string)string{
 for _,a:=range t.Attr{if a.Namespace==""&&a.Key==key{return a.Val}}
 return ""
}
func hasWord(s,w string)bool{for _,v:=range strings.Fields(strings.ToLower(s)){if v==w{return true}};return false}
func appendText(b *strings.Builder,s string,max int){
 if b.Len()>=max{return}
 s=strings.TrimSpace(s);if s==""{return}
 if b.Len()>0{b.WriteByte(' ')}
 left:=max-b.Len()
 if len(s)>left{n:=left;for n>0&&!utf8.RuneStart(s[n]){n--};s=s[:n]}
 b.WriteString(s)
}
func resolve(base *url.URL,raw string)string{
 if raw==""||len(raw)>4096{return ""}
 u,e:=url.Parse(strings.TrimSpace(raw));if e!=nil{return ""}
 n,e:=registry.Normalize(base.ResolveReference(u).String());if e!=nil{return ""};return n
}

// Extract accepts UTF-8 only initially; legacy character sets require
// a separately bounded decoder. It scans the entire response even after
// the text buffer is full so late restrictive metadata is not skipped.
func Extract(raw []byte,headers http.Header,source string)(Result,error){
 var out Result
 if len(raw)==0||len(raw)>MaxHTML||!utf8.Valid(raw){return out,errors.New("invalid or oversized UTF-8 HTML")}
 media,params,e:=mime.ParseMediaType(headers.Get("Content-Type"))
 if e!=nil||(media!="text/html"&&media!="application/xhtml+xml"){return out,errors.New("invalid HTML media type")}
 if cs:=strings.ToLower(params["charset"]);cs!=""&&cs!="utf-8"&&cs!="utf8"&&cs!="us-ascii"{return out,errors.New("unsupported charset")}
 n,e:=registry.Normalize(source);if e!=nil||n!=source{return out,errors.New("invalid source URL")}
 base,e:=url.Parse(n);if e!=nil{return out,e}
 for _,v:=range headers.Values("X-Robots-Tag"){r,f:=directives(v);out.Restricted=out.Restricted||r;out.NoFollow=out.NoFollow||f}
 z:=html.NewTokenizer(bytes.NewReader(raw));z.SetMaxBuf(256<<10)
 var title,body,headings strings.Builder
 out.Input.HeadingStructure.Observed=true
 var cms document.CMSDetector
 var structured document.StructuredDetector
 var ld bytes.Buffer
 ldActive,ldOverflow:=false,false
 heading:=""
 seen:=map[string]bool{}
 inTitle,inBody:=false,false
 // Skip raw text and hidden semantic containers. For malformed nesting
 // fail conservatively rather than interpret script/style as main content.
 skip:=[]string{}
 for count:=0;count<MaxTokens;count++{
  kind:=z.Next()
  if kind==html.ErrorToken{
   if z.Err()!=io.EOF{return Result{},z.Err()}
   if len(skip)>0||inTitle{return Result{},errors.New("incomplete HTML container")}
   out.Input.Title=title.String();out.Input.Body=body.String();out.Input.Headings=headings.String();out.Input.CMS,out.Input.CMSConfidence=cms.Result()
   out.Input.SchemaTypes,out.Input.EntityKey=structured.Result(base.Scheme+"://"+base.Host)
   if out.NoFollow{out.Links=nil}
   if !out.Restricted&&strings.TrimSpace(out.Input.Body)==""{return Result{},errors.New("empty extracted body")}
   return out,nil
  }
  switch kind{
  case html.StartTagToken,html.SelfClosingTagToken:
   t:=z.Token();tag:=t.Data
   // Inspect metadata independently of body extraction. Any recognized
   // restrictive robots product directive is conservatively respected.
   if tag=="meta"{
    name:=strings.ToLower(strings.TrimSpace(attr(t,"name")))
    if name=="robots"||name=="olybot"||name=="googlebot"||name=="yandex"{
     r,f:=directives(attr(t,"content"));out.Restricted=out.Restricted||r;out.NoFollow=out.NoFollow||f
    }
    if name=="generator"&&len(skip)==0&&!inBody{cms.Generator(attr(t,"content"))}
    if name=="description"&&out.Input.Description==""{var b strings.Builder;appendText(&b,attr(t,"content"),8192);out.Input.Description=b.String()}
    cs:=strings.ToLower(strings.TrimSpace(attr(t,"charset")))
    if cs!=""&&cs!="utf-8"&&cs!="utf8"&&cs!="us-ascii"{return Result{},errors.New("unsupported meta charset")}
   }
   if len(skip)>0{
    if tag==skip[len(skip)-1]&&kind==html.StartTagToken{if len(skip)>=64{return Result{},errors.New("HTML nesting limit")};skip=append(skip,tag)}
    continue
   }
   if tag=="script"{
    cms.Asset(base,attr(t,"src"))
    if kind==html.StartTagToken&&strings.EqualFold(strings.TrimSpace(attr(t,"type")),"application/ld+json")&&attr(t,"src")==""{ldActive=true;ldOverflow=false;ld.Reset()}
   }
   if tag=="link"&&hasWord(attr(t,"rel"),"stylesheet"){cms.Asset(base,attr(t,"href"))}
   switch tag{
   case "script","style","template","noscript","svg","iframe","textarea","select":
    if kind==html.StartTagToken{skip=append(skip,tag)}
    continue
   case "title":inTitle=true
   case "body":inBody=true
   case "h1","h2","h3","h4","h5","h6":if inBody&&kind==html.StartTagToken{heading=tag;out.Input.HeadingStructure.Add(int(tag[1]-'0'))}
   case "link":
    if out.Canonical==""&&hasWord(attr(t,"rel"),"canonical"){out.Canonical=resolve(base,attr(t,"href"))}
   case "a":
    rel:=attr(t,"rel")
    if len(out.Links)<MaxLinks&&!hasWord(rel,"nofollow")&&!hasWord(rel,"sponsored")&&!hasWord(rel,"ugc"){
     link:=resolve(base,attr(t,"href"));if link!=""&&link!=source&&!seen[link]{seen[link]=true;out.Links=append(out.Links,link)}
    }
   }
  case html.EndTagToken:
   t:=z.Token();if len(skip)>0{if t.Data==skip[len(skip)-1]{
    if ldActive&&t.Data=="script"&&len(skip)==1{if ldOverflow{structured.Add(nil)}else{structured.Add(ld.Bytes())};ldActive=false;ld.Reset()}
    skip=skip[:len(skip)-1]
   };continue}
   if t.Data=="title"{inTitle=false};if t.Data=="body"{inBody=false;heading=""};if t.Data==heading{heading=""}
  case html.TextToken:
   if len(skip)>0{
    if ldActive&&!ldOverflow&&len(skip)==1&&skip[0]=="script"{raw:=z.Text();if len(raw)>document.MaxStructuredBlock-ld.Len(){ldOverflow=true;ld.Reset()}else{ld.Write(raw)}}
    continue
   }
   s:=string(z.Text());if inTitle{appendText(&title,s,8192)}else if inBody{appendText(&body,s,document.MaxBody);if heading!=""{appendText(&headings,s,document.MaxHeadings)}}
  }
 }
 return Result{},errors.New("HTML token budget exceeded")
}
