package document

import (
 "strings"
 "unicode"
)

// QualityReason identifies a high-confidence non-content response, not a
// judgment about the legitimacy, accuracy or legality of an entire website.
type QualityReason string

const (
 QualityOK QualityReason = ""
 QualityParked QualityReason = "parked_domain"
 QualitySoft404 QualityReason = "soft_404"
 QualityPlaceholder QualityReason = "placeholder"
 QualityRestrictedOffer QualityReason = "restricted_offer"
 QualityAdultMedia QualityReason = "adult_media"
 QualityUnsafeCommercial QualityReason = "unsafe_commercial"
 QualityDoorwaySpam QualityReason = "doorway_spam"
)
func(r QualityReason)Rejected()bool{
 switch r{case QualityParked,QualitySoft404,QualityPlaceholder,QualityRestrictedOffer,QualityAdultMedia,QualityUnsafeCommercial,QualityDoorwaySpam:return true}
 return false
}

func qualityWords(s string)string{
 return strings.Join(strings.FieldsFunc(strings.ToLower(s),func(r rune)bool{return !unicode.IsLetter(r)&&!unicode.IsDigit(r)})," ")
}
func qualityHas(s string,phrases []string)bool{
 s=" "+s+" "
 for _,p:=range phrases{if strings.Contains(s," "+p+" "){return true}}
 return false
}
func qualityHeading(title,headings string,phrases []string)bool{
 // Require the whole title/heading or a short title starting with a marker.
 // A news article mentioning a 404 elsewhere is not a soft error.
 for _,raw:=range append([]string{title},strings.Split(headings," | ")...){
  v:=qualityWords(raw)
  if len(strings.Fields(v))>10{continue}
  for _,p:=range phrases{if v==p||strings.HasPrefix(v,p+" "){return true}}
 }
 return false
}

// EvaluateQuality uses already prepared bounded content. It never uses the
// URL or one quality flag alone as grounds to hide a page. Ambiguous pages,
// legitimate short cards and JS shells remain outside this hard gate.
func EvaluateQuality(p Prepared)QualityReason{
 if reason:=SafetyReason(p.Title,p.Headings,p.Body);reason.Rejected(){return reason}
 if DoorwaySpam(p){return QualityDoorwaySpam}
 if p.TokenCount<1||p.TokenCount>120{return QualityOK}
 if p.SchemaTypes&(SchemaProduct|SchemaArticle|SchemaService|SchemaLocalBusiness)!=0{return QualityOK}
 body:=qualityWords(p.Body)
 parkedHead:=[]string{"домен продается","домен продаётся","домен припаркован","купить этот домен","domain for sale","this domain is for sale","domain parked","parked domain"}
 parkedBody:=[]string{"домен выставлен на продажу","купить этот домен","домен припаркован","приобрести доменное имя","свяжитесь с владельцем домена","this domain is for sale","buy this domain","domain parking","make an offer for this domain"}
 if qualityHeading(p.Title,p.Headings,parkedHead)&&qualityHas(body,parkedBody){return QualityParked}
 missingHead:=[]string{"404","ошибка 404","страница не найдена","page not found","404 not found","not found"}
 missingBody:=[]string{"страница не найдена","запрашиваемая страница не найдена","страница была удалена","такой страницы не существует","page not found","the requested page was not found","the page you are looking for","requested url was not found"}
 missingAction:=[]string{"вернуться на главную","перейти на главную","на главную страницу","return to home","back to home","go to homepage","проверьте адрес","check the url"}
 if qualityHeading(p.Title,p.Headings,missingHead)&&qualityHas(body,missingBody)&&qualityHas(body,missingAction){return QualitySoft404}
 placeholderHead:=[]string{"сайт в разработке","сайт на реконструкции","сайт временно недоступен","скоро открытие","coming soon","website under construction","site under construction","default web site page","welcome to nginx","apache2 default page"}
 placeholderBody:=[]string{"скоро здесь будет сайт","сайт находится в разработке","сайт находится на реконструкции","ведутся технические работы","пожалуйста зайдите позже","our website is under construction","please check back later","if you see this page","this is the default welcome page","this is the default web page"}
 if qualityHeading(p.Title,p.Headings,placeholderHead)&&qualityHas(body,placeholderBody){return QualityPlaceholder}
 return QualityOK
}
