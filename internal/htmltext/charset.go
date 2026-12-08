package htmltext

import(
 "errors"
 "strings"
 "unicode/utf8"
)
func charsetName(raw string)string{
 switch strings.ToLower(strings.TrimSpace(raw)){case "","utf-8","utf8":return "utf-8";case "us-ascii":return "us-ascii";case "windows-1251","cp1251":return "windows-1251"}
 return ""
}
// The only legacy profile supported is an explicit HTTP Windows-1251
// declaration. No guessed charset, replacement characters or network lookup.
var cp1251=[64]rune{
 0x0402,0x0403,0x201a,0x0453,0x201e,0x2026,0x2020,0x2021,
 0x20ac,0x2030,0x0409,0x2039,0x040a,0x040c,0x040b,0x040f,
 0x0452,0x2018,0x2019,0x201c,0x201d,0x2022,0x2013,0x2014,
 0,0x2122,0x0459,0x203a,0x045a,0x045c,0x045b,0x045f,
 0x00a0,0x040e,0x045e,0x0408,0x00a4,0x0490,0x00a6,0x00a7,
 0x0401,0x00a9,0x0404,0x00ab,0x00ac,0x00ad,0x00ae,0x0407,
 0x00b0,0x00b1,0x0406,0x0456,0x0491,0x00b5,0x00b6,0x00b7,
 0x0451,0x2116,0x0454,0x00bb,0x0458,0x0405,0x0455,0x0457,
}
func decodeHTML(raw []byte,cs string)([]byte,error){
 if len(raw)==0||len(raw)>MaxHTML{return nil,errors.New("HTML wire size")}
 switch cs{
 case "utf-8":
  if utf8.Valid(raw){return raw,nil}
 case "us-ascii":
  for _,b:=range raw{if b>=128{return nil,errors.New("non-ASCII HTML")}};return raw,nil
 case "windows-1251":
  out:=make([]byte,0,len(raw))
  for _,b:=range raw{
   r:=rune(b)
   if b>=0xc0{r=0x0410+rune(b-0xc0)}else if b>=0x80{r=cp1251[b-0x80]}
   if r==0||len(out)+utf8.RuneLen(r)>MaxHTML{return nil,errors.New("invalid or oversized decoded HTML")}
   out=utf8.AppendRune(out,r)
  };return out,nil
 }
 return nil,errors.New("invalid or unsupported HTML charset")
}
