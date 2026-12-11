package document

// IsAccessChallenge identifies temporary browser/CAPTCHA interstitials.
// Require both a narrow heading and a corroborating body; never treat
// a legitimate article about security or a lone keyword as an error.
func IsAccessChallenge(p Prepared)bool{
 if p.TokenCount<1||p.TokenCount>300||p.SchemaTypes&(SchemaArticle|SchemaProduct|SchemaService|SchemaLocalBusiness)!=0{return false}
 headings:=[]string{"just a moment","checking your browser","attention required","verify you are human","access denied","проверка браузера","проверка безопасности","подтвердите что вы человек","доступ ограничен"}
 cues:=[]string{"verify you are human","checking your browser before accessing","enable javascript and cookies to continue","complete the security check","verify that you are human","checking if the site connection is secure","подтвердите что вы не робот","подтвердите что вы человек","проверка вашего браузера","включите javascript и cookies"}
 return qualityHeading(p.Title,p.Headings,headings)&&qualityHas(qualityWords(p.Body),cues)
}
