package search

import (
 "errors"
 "strings"
 "unicode"
 "unicode/utf8"
)

type Term struct { Text string; Phrase bool; Exact bool }
type Plan struct { Branches [][]Term; Excluded []Term; Site string }
var ErrQuery = errors.New("unsupported or invalid search query")

// Parse supports implicit AND, uppercase OR, quoted phrases, global minus
// exclusions and exact-host site:. It never accepts a raw engine expression.
func Parse(raw string) (Plan,error) {
 p:=Plan{Branches:[][]Term{{}}}
 if !utf8.ValidString(raw)||len(raw)>1024||utf8.RuneCountInString(raw)>256{return Plan{},ErrQuery}
 rs:=[]rune(raw); count:=0
 for i:=0;i<len(rs); {
  if unicode.IsSpace(rs[i]){i++;continue}
  neg:=rs[i]=='-';if neg{i++;if i==len(rs)||unicode.IsSpace(rs[i]){return Plan{},ErrQuery}}
  exact:=rs[i]=='=';if exact{i++;if i==len(rs)||unicode.IsSpace(rs[i]){return Plan{},ErrQuery}}
  quoted:=rs[i]=='"';start:=i
  if quoted {i++;start=i;for i<len(rs)&&rs[i]!='"'{i++};if i==len(rs){return Plan{},ErrQuery}} else {for i<len(rs)&&!unicode.IsSpace(rs[i]){i++}}
  value:=string(rs[start:i]);if quoted{i++;if i<len(rs)&&!unicode.IsSpace(rs[i]){return Plan{},ErrQuery}}
  if !quoted&&!neg&&!exact&&value=="OR"{
   if len(p.Branches)>=3||len(p.Branches[len(p.Branches)-1])==0{return Plan{},ErrQuery};p.Branches=append(p.Branches,[]Term{});continue
  }
  if !quoted&&!neg&&!exact&&strings.HasPrefix(strings.ToLower(value),"site:"){
   site:=strings.ToLower(strings.TrimSuffix(value[5:],"."));if p.Site!=""||!validHost(site){return Plan{},ErrQuery};p.Site=site;continue
  }
  // Punctuation is reduced to boundaries, not interpreted as engine syntax.
  // Keep the original grouping for model/SKU strings such as 1C-Bitrix.
  words:=strings.FieldsFunc(strings.ToLower(value),func(r rune)bool{return !unicode.IsLetter(r)&&!unicode.IsDigit(r)})
  if len(words)==0{return Plan{},ErrQuery}
  for _,w:=range words{if utf8.RuneCountInString(w)>64{return Plan{},ErrQuery}}
  count+=len(words);if count>24{return Plan{},ErrQuery}
  // Explicit exact syntax rejects unsupported punctuation rather than silently
  // interpreting it as a different operator. Models/identifiers use exact tokens.
  if exact{for _,r:=range value{if !unicode.IsLetter(r)&&!unicode.IsDigit(r)&&!unicode.IsSpace(r)&&r!='-'&&r!='.'&&r!='_'&&r!='/'{return Plan{},ErrQuery}}}
  // Protect numeric/alphanumeric identifiers, not arbitrary plain words.
  for _,r:=range value{if unicode.IsDigit(r){exact=true;break}}
  term:=Term{Text:strings.Join(words," "),Phrase:quoted||len(words)>1,Exact:exact}
  if neg{p.Excluded=append(p.Excluded,term)}else{j:=len(p.Branches)-1;p.Branches[j]=append(p.Branches[j],term)}
 }
 for _,b:=range p.Branches{if len(b)==0{return Plan{},ErrQuery}}
 return p,nil
}
func validHost(h string)bool{
 if len(h)>253||!strings.Contains(h,"."){return false}
 for _,s:=range strings.Split(h,"."){
  if len(s)==0||len(s)>63||s[0]=='-'||s[len(s)-1]=='-'{return false}
  for _,c:=range s{if !(c>='a'&&c<='z'||c>='0'&&c<='9'||c=='-'){return false}}
 }
 return true
}
