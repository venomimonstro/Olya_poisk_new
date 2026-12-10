package search

import("context";"strings";"testing")

func TestLiteralProbeBeforeRecovery(t *testing.T){
 for _,q:=range []string{"как работает двигатель","что такое инфляция","почему небо голубое","как приготовить борщ","какой ноутбук лучше"}{
  v:=webVariants(q,nil)
  if len(v)==0||v[0]!=q{t.Fatal(q,v)}
  for _,p:=range v{if strings.Contains(p," выбор")||strings.Contains(p," обзор"){t.Fatal("invented term",q,v)}}
 }
}
func TestOriginalRareWordNotReplacedByGuess(t *testing.T){
 // The lexicon has "квартира". A misspelling in a different proper name
 // must not impose the inferred apartment family on original retrieval.
 q:="кввртира"
 req:=objectRequirements(q,nil)
 if len(req.groups)!=0||req.topic!=""{t.Fatal(req)}
 got,e:=searchWebQuery(context.Background(),q,func(_ context.Context,s string)([]Hit,error){if s!=q{t.Fatal("unexpected fallback",s)};return []Hit{{Title:q}},nil},nil)
 if e!=nil||len(got.Hits)!=1||got.Suggestion!=""{t.Fatal(got,e)}
}
func TestContradictoryTitleCannotUseMenu(t *testing.T){
 ctx:=context.WithValue(context.Background(),objectKey{},objectRequirements("купить квартиру",nil))
 if objectEvidence(ctx,Plan{},Hit{Title:"Купить автомобиль"},Presentation{Headings:"Квартиры в Москве | Контакты"}){t.Fatal("menu rescued contradictory title")}
 if !objectEvidence(ctx,Plan{},Hit{Title:"Предложения"},Presentation{Headings:"Квартиры в Москве"}){t.Fatal("valid neutral title")}
}
func TestDefinitionIntent(t *testing.T){
 if !informational("что такое инфляция")||ProductIntent("что такое инфляция")||classifyIntent("где находится музей")!=intentLocal{t.Fatal("question intent")}
}
