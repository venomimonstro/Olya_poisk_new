package document

import (
 "strings"
 "unicode"
)
// ContentProfile is versioned, deterministic evidence, not a publication
// rule. Unknown/ambiguous types remain unknown instead of guessing.
type ContentProfile struct{
 Kind,Language string
 Flags int
}
const (
 QualityShort=1<<iota
 QualityRepetitive
 QualityNoTitle
 QualityNoHeadings
 QualitySparseLetters
 QualityMask=QualityShort|QualityRepetitive|QualityNoTitle|QualityNoHeadings|QualitySparseLetters
)
func classify(p Prepared,words []string,unique int)ContentProfile{
 c:=ContentProfile{Kind:"unknown",Language:"unknown"}
 // Multiple conflicting content types are not silently resolved.
 mask:=p.SchemaTypes&(SchemaProduct|SchemaArticle|SchemaService|SchemaLocalBusiness)
 switch mask{
 case SchemaProduct:c.Kind="product"
 case SchemaArticle:c.Kind="article"
 case SchemaService:c.Kind="service"
 case SchemaLocalBusiness:c.Kind="local_business"
 case 0:if p.SchemaTypes&SchemaOrganization!=0{c.Kind="organization"}
 }
 var cy,la,other,visible,letters int
 for _,r:=range p.Body{
  if !unicode.IsSpace(r){visible++}
  if !unicode.IsLetter(r){continue}
  letters++
  switch{case unicode.In(r,unicode.Cyrillic):cy++;case unicode.In(r,unicode.Latin):la++;default:other++}
 }
 // Script detection deliberately does not equate all Cyrillic to Russian.
 if letters>=20{
  switch{case cy*100>=letters*80:c.Language="cyrillic";case la*100>=letters*80:c.Language="latin";case other*100>=letters*80:c.Language="other";default:c.Language="mixed"}
 }
 if len(words)<30{c.Flags|=QualityShort}
 if len(words)>=100&&unique*10<len(words){c.Flags|=QualityRepetitive}
 if strings.TrimSpace(p.Title)==""{c.Flags|=QualityNoTitle}
 if strings.TrimSpace(p.Headings)==""{c.Flags|=QualityNoHeadings}
 if visible>=40&&letters*5<visible{c.Flags|=QualitySparseLetters}
 return c
}
func(c ContentProfile)Valid()bool{
 switch c.Kind{case "unknown","product","article","service","local_business","organization":default:return false}
 switch c.Language{case "unknown","cyrillic","latin","other","mixed":default:return false}
 return c.Flags>=0&&c.Flags&^QualityMask==0
}
