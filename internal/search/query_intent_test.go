package search

import("context";"testing";"strings")
func TestIntentClassification(t *testing.T){
 for _,tc:=range []struct{q string;i queryIntent}{
 {"как купить автомобиль",intentInformation},{"где купить квартиру",intentPurchase},{"снять квартиру Москва",intentRental},{"стоматология рядом",intentLocal},{"официальный сайт BMW",intentNavigation},{"ремонт квартиры",intentUnknown},
 }{if i:=classifyIntent(tc.q);i!=tc.i{t.Fatal(tc,i)}}
}
func TestPreserveConstraints(t *testing.T){
 for _,q:=range []string{"купить авто без кредита","квартира не в Москве","ремонт кроме двигателя","купить BMW X5 -кредит","\"купить квартиру\""}{
  v:=webVariants(q,nil);if len(v)!=1||v[0]!=q{t.Fatal(q,v)}
 }
}
func TestPurchaseRecoveryKeepsObjectAndModel(t *testing.T){
 v:=webVariants("купить BMW X5",nil);found:=false
 for _,s:=range v{if !strings.Contains(strings.ToLower(s),"bmw")||!strings.Contains(strings.ToLower(s),"x5"){t.Fatal(v)};if s=="bmw x5"{found=true}}
 if !found{t.Fatal(v)}
}
func TestOriginalIntentAndCoverageRanking(t *testing.T){
 ctx:=context.WithValue(context.Background(),webIntentKey{},intentRental)
 a:=Hit{Title:"Аренда квартир в Москве"};b:=Hit{Title:"Продажа квартир в Москве"}
 if intentEvidence(ctx,a,Presentation{})<=intentEvidence(ctx,b,Presentation{}){t.Fatal("rent")}
 ctx=context.WithValue(ctx,originalTermsKey{},originalTerms("купить квартиру ремонт",nil))
 if originalCoverageWeight(ctx,Hit{Title:"Квартиры — ремонт"},Presentation{})<=originalCoverageWeight(ctx,Hit{Title:"Квартиры"},Presentation{}){t.Fatal("original query evidence")}
 if ProductIntent("купить квартиру")||ProductIntent("снять квартиру")||ProductIntent("стоматология рядом"){t.Fatal("wrong vertical")}
}

func TestApplianceIsNotAutomotive(t *testing.T){
 raw:="купить стиральную машину"
 req:=objectRequirements(raw,nil)
 if req.topic=="auto"{t.Fatal(req)}
 ctx:=context.WithValue(context.Background(),objectKey{},req)
 if !objectEvidence(ctx,Plan{},Hit{Title:"Стиральные машины в продаже"},Presentation{})||objectEvidence(ctx,Plan{},Hit{Title:"Продажа автомобилей"},Presentation{}){t.Fatal("appliance object")}
 if !ProductIntent("телефон"){t.Fatal("product phone suppressed")}
}
