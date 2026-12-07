package document

import (
 "net/url"
 "strings"
 "testing"
)
func TestCMSDetector(t *testing.T){
 base,_:=url.Parse("https://example.org/catalog/item")
 for _,tc:=range []struct{generator,asset,name string;confidence int}{
  {"WordPress 6.9","/wp-content/themes/x.css","wordpress",2},
  {"","/bitrix/js/core.js","bitrix",1},
  {"1C-Bitrix","","bitrix",1},
  {"Drupal 10","https://other.org/wp-content/x.css","drupal",1},
  {"WordPress 6","/bitrix/js/x.js","",0},
  {"notwordpress","/catalog/wp-content/x.css","",0},
  {"","//other.org/wp-content/x.css","",0},
  {"","/wp-contentish/x.css","",0},
 }{
  var d CMSDetector;d.Generator(tc.generator);d.Asset(base,tc.asset)
  name,confidence:=d.Result();if name!=tc.name||confidence!=tc.confidence||!ValidCMS(name,confidence){t.Fatal(tc,name,confidence)}
 }
 var conflict CMSDetector;conflict.Generator("WordPress");conflict.Generator("Drupal");if name,c:=conflict.Result();name!=""||c!=0{t.Fatal(name,c)}
}
func TestMetadataRevision(t *testing.T){
 a,e:=Prepare(Input{Body:"body"});if e!=nil{t.Fatal(e)}
 b,e:=Prepare(Input{Body:"body",Headings:" Heading\n second ",CMS:"wordpress",CMSConfidence:2});if e!=nil{t.Fatal(e)}
 if a.ContentHash!=b.ContentHash||a.RevisionHash==b.RevisionHash||b.Headings!="Heading second"{t.Fatal(a,b)}
 c,e:=Prepare(Input{Body:"body",Headings:"Heading second",CMS:"wordpress",CMSConfidence:1});if e!=nil||c.RevisionHash==b.RevisionHash{t.Fatal(c,e)}
 for _,in:=range []Input{{Body:"x",CMS:"invented",CMSConfidence:1},{Body:"x",CMS:"",CMSConfidence:2},{Body:"x",CMS:"wordpress"},{Body:"x",Headings:strings.Repeat("a",MaxHeadings+1)}}{if _,e=Prepare(in);e==nil{t.Fatal("invalid metadata accepted")}}
}
