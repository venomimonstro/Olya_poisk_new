package sitemap

import(
 "bytes"
 "encoding/xml"
 "errors"
 "io"
 "strings"
)
const atomNS="http://www.w3.org/2005/Atom"
// parseDiscovery chooses one strict XML grammar from the root. RSS 2.0
// and Atom 1.0 yield URL hints only; no content, enclosure, external
// resource, xml:base or timestamp is used as authoritative evidence.
func parseDiscovery(body []byte,emit func(Entry)error)(Report,error){
 d:=xml.NewDecoder(bytes.NewReader(body));d.Strict=true
 for i:=0;i<32;i++{
  tok,e:=d.Token();if e!=nil{return Report{},e}
  switch t:=tok.(type){
  case xml.Directive:return Report{},errors.New("XML directives prohibited")
  case xml.StartElement:
   if t.Name.Local=="rss"&&t.Name.Space==""||t.Name.Local=="feed"&&t.Name.Space==atomNS{return parseFeed(body,emit)}
   return Parse(bytes.NewReader(body),emit)
  case xml.CharData:if strings.TrimSpace(string(t))!=""{return Report{},errors.New("invalid XML preamble")}
  }
 }
 return Report{},errors.New("XML preamble limit")
}
func parseFeed(body []byte,emit func(Entry)error)(Report,error){
 var out Report
 d:=xml.NewDecoder(bytes.NewReader(body));d.Strict=true
 depth,nodes,items,channels:=0,0,0,0
 root:="";channel,item,closed,field,linked:=false,false,false,false,false
 var link string;var text strings.Builder
 for{
  tok,e:=d.Token();if e==io.EOF{break};if e!=nil{return Report{},e}
  nodes++;if nodes>200000||depth>16{return Report{},errors.New("feed structure limit")}
  switch t:=tok.(type){
  case xml.Directive:return Report{},errors.New("feed XML directive")
  case xml.StartElement:
   depth++;if depth>16||len(t.Attr)>32||closed{return Report{},errors.New("feed structure limit")}
   for _,a:=range t.Attr{if a.Name.Space=="http://www.w3.org/XML/1998/namespace"&&a.Name.Local=="base"{return Report{},errors.New("feed xml:base unsupported")}}
   if depth==1{
    if t.Name.Local=="rss"&&t.Name.Space==""{root="rss";version:="";for _,a:=range t.Attr{if a.Name.Space==""&&a.Name.Local=="version"{version=a.Value}};if version!="2.0"{return Report{},errors.New("unsupported RSS version")}}else if t.Name.Local=="feed"&&t.Name.Space==atomNS{root="atom"}else{return Report{},errors.New("invalid feed root")}
   }else if field{return Report{},errors.New("nested feed link")
   }else if root=="rss"&&depth==2{
    if t.Name.Local!="channel"||t.Name.Space!=""||channels!=0{return Report{},errors.New("invalid RSS channel")};channel=true;channels++
   }else if root=="rss"&&depth==3&&channel&&t.Name.Local=="item"&&t.Name.Space==""||root=="atom"&&depth==2&&t.Name.Local=="entry"&&t.Name.Space==atomNS{
    items++;if items>5000{return Report{},errors.New("feed entry limit")};item=true;linked=false;link="";text.Reset()
   }else if item&&root=="rss"&&depth==4&&t.Name.Local=="link"&&t.Name.Space==""{
    if linked{return Report{},errors.New("duplicate RSS link")};linked=true;field=true;text.Reset()
   }else if item&&root=="atom"&&depth==3&&t.Name.Local=="link"&&t.Name.Space==atomNS{
    rel,href:="","";for _,a:=range t.Attr{if a.Name.Space!=""{continue};switch a.Name.Local{case "rel":rel=a.Value;case "href":href=a.Value}}
    if rel==""||rel=="alternate"{if linked{return Report{},errors.New("ambiguous Atom alternate")};linked=true;link=href}
   }
  case xml.CharData:
   if field{if text.Len()+len(t)>4096{return Report{},errors.New("feed link limit")};text.Write(t)}else if depth<2&&strings.TrimSpace(string(t))!=""{return Report{},errors.New("unexpected feed text")}
  case xml.EndElement:
   if field&&depth==4{link=strings.TrimSpace(text.String());field=false}
   if item&&(root=="rss"&&depth==3||root=="atom"&&depth==2){
    item=false
    if len(link)>4096{return Report{},errors.New("feed link limit")}
    if strings.HasPrefix(link,"https://")||strings.HasPrefix(link,"http://"){if e:=emit(Entry{Location:link});e!=nil{return Report{},e};out.Entries++}else{out.Partial=true}
   }
   if root=="rss"&&depth==2{channel=false};if depth==1{closed=true};depth--
  }
 }
 if !closed||depth!=0||root=="rss"&&channels!=1{return Report{},errors.New("incomplete feed")}
 return out,nil
}
