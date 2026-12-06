// Package sitemap parses bounded XML streams without executing external entities.
package sitemap
import(
 "encoding/xml"
 "errors"
 "io"
 "strings"
)
const MaxBytes int64=50<<20
const MaxEntries=50000
const ns="http://www.sitemaps.org/schemas/sitemap/0.9"
type Entry struct{ Location,LastModified string; Index bool }
type Report struct{ Entries int; Partial bool; Index bool }
// Parse delivers entries to a staging callback. Caller must discard staged
// entries on error, and validate/admit each URL independently.
func Parse(r io.Reader,emit func(Entry)error)(Report,error){
 var report Report
 if emit==nil{return report,errors.New("missing sitemap callback")}
 lr:=&io.LimitedReader{R:r,N:MaxBytes+1}
 d:=xml.NewDecoder(lr);d.Strict=true
 depth:=0;root:="";rootNS:="";closed:=false;nodes:=0
 var item Entry
 field:="";var value strings.Builder
 seenLoc,seenDate:=false,false
 for{
  tok,e:=d.Token()
  if e==io.EOF{break};if e!=nil{return report,e}
  if lr.N<=0{return report,errors.New("sitemap byte limit")}
  nodes++;if nodes>2000000{return report,errors.New("sitemap token limit")}
  switch t:=tok.(type){
  case xml.Directive:return report,errors.New("XML directives prohibited")
  case xml.StartElement:
   depth++;if depth>16||len(t.Attr)>64{return report,errors.New("XML structure limit")}
   if depth==1{
    if closed||root!=""||(t.Name.Local!="urlset"&&t.Name.Local!="sitemapindex")||(t.Name.Space!=""&&t.Name.Space!=ns){return report,errors.New("invalid sitemap root")}
    root=t.Name.Local;rootNS=t.Name.Space;report.Index=root=="sitemapindex"
   }else if depth==2{
    expected:="url";if report.Index{expected="sitemap"}
    if t.Name.Local!=expected||t.Name.Space!=rootNS{return report,errors.New("invalid sitemap entry")}
    item=Entry{Index:report.Index};seenLoc=false;seenDate=false
   }else if depth==3&&t.Name.Space==rootNS&&(t.Name.Local=="loc"||t.Name.Local=="lastmod"){
    if (t.Name.Local=="loc"&&seenLoc)||(t.Name.Local=="lastmod"&&seenDate){return report,errors.New("duplicate sitemap field")}
    field=t.Name.Local;value.Reset()
   }else if field!=""{return report,errors.New("nested sitemap field")}
  case xml.CharData:
   if field!=""{
    if value.Len()+len(t)>4096{return report,errors.New("sitemap field limit")}
    value.Write(t)
   }else if depth<2&&strings.TrimSpace(string(t))!=""{return report,errors.New("unexpected XML text")}
  case xml.EndElement:
   if depth==3&&field!=""{
    v:=strings.TrimSpace(value.String())
    if field=="loc"{item.Location=v;seenLoc=true}else{item.LastModified=v;seenDate=true};field=""
   }
   if depth==2{
    if !seenLoc||item.Location==""{return report,errors.New("missing sitemap loc")}
    if report.Entries>=MaxEntries{return report,errors.New("sitemap entry limit")}
    if e:=emit(item);e!=nil{return report,e};report.Entries++
   }
   if depth==1{closed=true};depth--
  }
 }
 if !closed||depth!=0||lr.N<=0{return report,errors.New("incomplete sitemap")}
 return report,nil
}
