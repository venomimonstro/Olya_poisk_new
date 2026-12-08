package search

import (
 "math/rand"
 "strings"
 "testing"
)

func TestPreparedQualityParity(t *testing.T){
 rng:=rand.New(rand.NewSource(42))
 words:=[]string{"ремонт","квартиры","Москва","test","1c","товар","телефон","доставка","без","бесплатно","ё","цена"}
 text:=func(n int)string{
  parts:=make([]string,n)
  for i:=range parts{parts[i]=words[rng.Intn(len(words))]}
  return strings.Join(parts," ")
 }
 for i:=0;i<2000;i++{
  terms:=[]Term{{Text:strings.ToLower(text(rng.Intn(4)+1)),Phrase:i%2==0},{Text:strings.ToLower(text(rng.Intn(3)+1)),Exact:i%3==0}}
  h:=Hit{Title:text(rng.Intn(32)),Snippet:text(rng.Intn(48))}
  if got,want:=prepareQuality(terms).score(h),qualityMultiplier(terms,h);got!=want{t.Fatalf("score mismatch: %v != %v",got,want)}
 }
 for _,terms:=range [][]Term{nil,{{Text:"ремонт квартиры",Phrase:true}},{{Text:"a b c d e f g h i j k l m n o p q r s t u v w x y z aa ab ac ad ae af ag"}}}{
  for _,h:=range []Hit{{},{Title:"ремонт ремонт ремонт ремонт ремонт ремонт квартиры квартиры"},{Title:"a ag b",Snippet:"ag a"}}{
   if got,want:=prepareQuality(terms).score(h),qualityMultiplier(terms,h);got!=want{t.Fatalf("edge score mismatch: %v != %v",got,want)}
  }
 }
}

var benchmarkQuality float64
func BenchmarkQualityBranch(b *testing.B){
 terms:=[]Term{{Text:"ремонт квартиры",Phrase:true},{Text:"москва"},{Text:"доставка"},{Text:"цена"}}
 hits:=make([]Hit,100)
 for i:=range hits{hits[i]=Hit{Title:"Ремонт квартиры в Москве цена работ",Snippet:"Качественный ремонт квартиры, доставка материалов, договор и цена работ. Москва."}}
 b.Run("legacy",func(b *testing.B){b.ReportAllocs();for i:=0;i<b.N;i++{for _,h:=range hits{benchmarkQuality=qualityMultiplier(terms,h)}}})
 b.Run("prepared",func(b *testing.B){b.ReportAllocs();for i:=0;i<b.N;i++{p:=prepareQuality(terms);for _,h:=range hits{benchmarkQuality=p.score(h)}}})
}
