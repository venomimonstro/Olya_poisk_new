// Package htmltext extracts bounded text and indexing directives using the
// maintained HTML5 tokenizer. It never executes script or resolves resources.
package htmltext

import (
 "bytes"
 "crypto/sha256"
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
 TemplateHash []byte // optional bounded semantic chrome fingerprint, never indexed separately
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
// Read only attributes used by the extractor. The tokenizer still scans
// all HTML and all policy metadata, but never materializes arbitrary inline
// styles, event handlers, framework data attributes or skipped subtree attrs.
// TagAttr unescapes values exactly as Token does; keep the first duplicate
// attribute in source order, as attr did previously.
func relevantToken(z *html.Tokenizer,tag string,more bool,inBody,skipped bool)html.Token{
 t:=html.Token{Data:tag}
 chrome:=false
 if inBody&&!skipped{switch tag{case "div","section","span","ul","ol","dialog":chrome=true}}
 if tag!="meta"&&(skipped||!chrome&&tag!="a"&&tag!="link"&&tag!="script"){return t}
 for more{
  key,value,next:=z.TagAttr();more=next
  keep:=false
  switch tag{
  case "meta":switch string(key){case "name","content","charset","http-equiv":keep=true}
  case "a":switch string(key){case "rel","href":keep=true}
  case "link":switch string(key){case "rel","href":keep=true}
  case "script":switch string(key){case "type","src":keep=true}
  default:if chrome{switch string(key){case "hidden","aria-hidden","role","class","id":keep=true}}
  }
  if keep{t.Attr=append(t.Attr,html.Attribute{Key:string(key),Val:string(value)})}
 }
 return t
}
func hasWord(s,w string)bool{for _,v:=range strings.Fields(strings.ToLower(s)){if v==w{return true}};return false}
func appendText(b *strings.Builder,s string,max int){
 if b.Len()>=max{return}
 s=strings.TrimSpace(s);if s==""{return}
 if b.Len()>0{if b.Len()+1>=max{return};b.WriteByte(' ')}
 left:=max-b.Len()
 if len(s)>left{n:=left;for n>0&&!utf8.RuneStart(s[n]){n--};s=s[:n]}
 b.WriteString(s)
}
// Conservative structural hints; do not exclude generic "content", "menu"
// or entire product/navigation categories solely by a substring match.
func hiddenChrome(t html.Token)bool{
 switch t.Data{case "div","section","span","ul","ol","dialog":default:return false}
 for _,a:=range t.Attr{if a.Namespace==""&&a.Key=="hidden"{return true}}
 if strings.EqualFold(attr(t,"aria-hidden"),"true"){return true}
 role:=strings.ToLower(attr(t,"role"));if role=="dialog"||role=="alertdialog"{return true}
 for _,v:=range strings.Fields(strings.ToLower(attr(t,"class")+" "+attr(t,"id"))){
  switch v{case "cookie-banner","cookie-consent","cookie-notice","cookie-popup","cookies-banner","gdpr-banner","modal-backdrop","popup-overlay","advertisement","ad-banner","ads-banner","social-share","share-buttons","site-footer","site-header","main-navigation","mobile-menu","breadcrumb","breadcrumbs":return true}
 }
 return false
}
func resolve(base *url.URL,raw string)string{
 if raw==""||len(raw)>4096{return ""}
 u,e:=url.Parse(strings.TrimSpace(raw));if e!=nil{return ""}
 n,e:=registry.Normalize(base.ResolveReference(u).String());if e!=nil{return ""};return n
}

// Extract accepts UTF-8, ASCII and explicitly declared Windows-1251. It scans the entire response even after
// the text buffer is full so late restrictive metadata is not skipped.
func Extract(raw []byte,headers http.Header,source string)(Result,error){
 var out Result
 if len(raw)==0||len(raw)>MaxHTML{return out,errors.New("invalid or oversized HTML")}
 media,params,e:=mime.ParseMediaType(headers.Get("Content-Type"))
 if e!=nil||(media!="text/html"&&media!="application/xhtml+xml"){return out,errors.New("invalid HTML media type")}
 cs:=charsetName(params["charset"]);raw,e=decodeHTML(raw,cs);if e!=nil{return out,e}
 n,e:=registry.Normalize(source);if e!=nil||n!=source{return out,errors.New("invalid source URL")}
 base,e:=url.Parse(n);if e!=nil{return out,e}
 for _,v:=range headers.Values("X-Robots-Tag"){r,f:=directives(v);out.Restricted=out.Restricted||r;out.NoFollow=out.NoFollow||f}
 z:=html.NewTokenizer(bytes.NewReader(raw));z.SetMaxBuf(256<<10)
 var title,body,headings,focused,chrome,firstHeading,headingText strings.Builder
 var preferredLinks,chromeLinks []string
 mainDepth,chromeDepth:=0,0
 var paragraph strings.Builder
 inParagraph:=false
 paragraphRank:=0
 finishParagraph:=func(){
  if !inParagraph{return};inParagraph=false
  v:=strings.TrimSpace(paragraph.String());paragraph.Reset()
  size:=utf8.RuneCountInString(v);if size<45||size>650{return}
  if strings.Count(v," ")<5||strings.Contains(v,"{{"){return}
  rank:=1;if mainDepth>0{rank=2}
  if rank>paragraphRank{out.Input.SnippetHint=v;paragraphRank=rank}
 }
 var headerChrome []bool
 balanced:=true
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
   finishParagraph()
   out.Input.Title=title.String();if strings.TrimSpace(out.Input.Title)==""{out.Input.Title=firstHeading.String()};out.Input.Body=body.String();if balanced&&mainDepth==0&&chromeDepth==0&&focused.Len()>=160&&focused.Len()*4>=body.Len(){out.Input.Body=focused.String()};out.Input.Headings=headings.String();out.Input.CMS,out.Input.CMSConfidence=cms.Result()
   out.Input.SchemaTypes,out.Input.EntityKey=structured.Result(base.Scheme+"://"+base.Host)
   out.Input.Facts=structured.Facts(source)
   if balanced&&mainDepth==0&&chromeDepth==0&&chrome.Len()>=64&&chrome.Len()<4096{sum:=sha256.Sum256([]byte(strings.Join(strings.Fields(chrome.String())," ")));out.TemplateHash=append([]byte(nil),sum[:]...)}
   out.Links=append(preferredLinks,chromeLinks...);if len(out.Links)>MaxLinks{out.Links=out.Links[:MaxLinks]};if out.NoFollow{out.Links=nil}
   if !out.Restricted&&strings.TrimSpace(out.Input.Body)==""{return Result{},errors.New("empty extracted body")}
   return out,nil
  }
  switch kind{
  case html.StartTagToken,html.SelfClosingTagToken:
   name,more:=z.TagName();tag:=string(name);t:=relevantToken(z,tag,more,inBody,len(skip)>0)
   // Inspect metadata independently of body extraction. Any recognized
   // restrictive robots product directive is conservatively respected.
   if tag=="meta"{
    name:=strings.ToLower(strings.TrimSpace(attr(t,"name")))
    if name=="robots"||name=="olybot"||name=="googlebot"||name=="yandex"{
     r,f:=directives(attr(t,"content"));out.Restricted=out.Restricted||r;out.NoFollow=out.NoFollow||f
    }
    if name=="generator"&&len(skip)==0&&!inBody{cms.Generator(attr(t,"content"))}
    if name=="description"&&out.Input.Description==""{var b strings.Builder;appendText(&b,attr(t,"content"),8192);out.Input.Description=b.String()}
    declared:=strings.TrimSpace(attr(t,"charset"))
    if strings.EqualFold(strings.TrimSpace(attr(t,"http-equiv")),"content-type"){
     _,p,err:=mime.ParseMediaType(attr(t,"content"));if err!=nil{return Result{},errors.New("invalid meta content type")}
     if v:=p["charset"];v!=""{if declared!=""&&charsetName(declared)!=charsetName(v){return Result{},errors.New("conflicting meta charset")};declared=v}
    }
    if declared!=""&&charsetName(declared)!=cs{return Result{},errors.New("conflicting or unsupported meta charset")}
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
   if inBody&&kind==html.StartTagToken&&hiddenChrome(t){skip=append(skip,tag);continue}
   switch tag{
   case "script","style","template","noscript","svg","iframe","textarea","select","form","button":
    if kind==html.StartTagToken{skip=append(skip,tag)}
    continue
   case "title":inTitle=true
   case "body":inBody=true
   case "p":if inBody&&chromeDepth==0&&kind==html.StartTagToken{finishParagraph();inParagraph=true;paragraph.Reset()}
   case "main","article":if inBody&&kind==html.StartTagToken{mainDepth++;if mainDepth>64{return Result{},errors.New("semantic nesting limit")}}
   case "header":if inBody&&kind==html.StartTagToken{isChrome:=mainDepth==0||chromeDepth>0;headerChrome=append(headerChrome,isChrome);if len(headerChrome)>64{return Result{},errors.New("semantic nesting limit")};if isChrome{chromeDepth++}}
   case "nav","footer","aside":if inBody&&kind==html.StartTagToken{chromeDepth++;if chromeDepth>64{return Result{},errors.New("semantic nesting limit")}}
   case "h1","h2","h3","h4","h5","h6":if inBody&&chromeDepth==0&&kind==html.StartTagToken{heading=tag;headingText.Reset();out.Input.HeadingStructure.Add(int(tag[1]-'0'))}
   case "link":
    if out.Canonical==""&&hasWord(attr(t,"rel"),"canonical"){out.Canonical=resolve(base,attr(t,"href"))}
   case "a":
    rel:=attr(t,"rel")
    if len(preferredLinks)+len(chromeLinks)<2*MaxLinks&&!hasWord(rel,"nofollow")&&!hasWord(rel,"sponsored")&&!hasWord(rel,"ugc"){
     link:=resolve(base,attr(t,"href"));if link!=""&&link!=source&&!seen[link]{if chromeDepth==0&&len(preferredLinks)<MaxLinks{seen[link]=true;preferredLinks=append(preferredLinks,link)}else if chromeDepth>0&&len(chromeLinks)<64{seen[link]=true;chromeLinks=append(chromeLinks,link)}}
    }
   }
  case html.EndTagToken:
   name,_:=z.TagName();tag:=string(name);if len(skip)>0{if tag==skip[len(skip)-1]{
    if ldActive&&tag=="script"&&len(skip)==1{if ldOverflow{structured.Add(nil)}else{structured.Add(ld.Bytes())};ldActive=false;ld.Reset()}
    skip=skip[:len(skip)-1]
   };continue}
   if tag=="p"||tag=="body"||tag=="main"||tag=="article"{finishParagraph()}
   if inBody{switch tag{case "main","article":if mainDepth>0{mainDepth--}else{balanced=false};case "header":if len(headerChrome)>0{if headerChrome[len(headerChrome)-1]&&chromeDepth>0{chromeDepth--};headerChrome=headerChrome[:len(headerChrome)-1]}else{balanced=false};case "nav","footer","aside":if chromeDepth>0{chromeDepth--}else{balanced=false}}}
   if tag=="title"{inTitle=false};if tag=="body"{inBody=false;heading=""};if tag==heading{v:=strings.TrimSpace(headingText.String());if v!=""{if headings.Len()>0&&headings.Len()+2<document.MaxHeadings{headings.WriteString(" |")};appendText(&headings,v,document.MaxHeadings);if heading=="h1"&&firstHeading.Len()==0{appendText(&firstHeading,v,8192)}};heading="";headingText.Reset()}
  case html.TextToken:
   if len(skip)>0{
    if ldActive&&!ldOverflow&&len(skip)==1&&skip[0]=="script"{raw:=z.Text();if len(raw)>document.MaxStructuredBlock-ld.Len(){ldOverflow=true;ld.Reset()}else{ld.Write(raw)}}
    continue
   }
   s:=string(z.Text());if inTitle{appendText(&title,s,8192)}else if inBody{if chromeDepth==0{if inParagraph{appendText(&paragraph,s,2048)};appendText(&body,s,document.MaxBody);if mainDepth>0{appendText(&focused,s,document.MaxBody)};if heading!=""{appendText(&headingText,s,2048)}}else{appendText(&chrome,s,4096)}}
  }
 }
 return Result{},errors.New("HTML token budget exceeded")
}
