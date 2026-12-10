package search
import "testing"
func TestCorpusVocabulary(t *testing.T){
 counts:=map[string]int{}
 observeVocabulary(counts,"Трансмиссия — технические характеристики")
 observeVocabulary(counts,"Трансмиссия и ремонт")
 lex:=extendVocabulary(nil,counts)
 if !lex.known["трансмиссия"]||correctWebToken("трансмисия",lex)!="трансмиссия"{t.Fatal("corpus typo not recovered")}
 if correctWebToken("х5",lex)!="x5"{t.Fatal("model identifier changed")}
 if distanceAtMost2([]rune("ремонт"),[]rune("ремант"))!=1{t.Fatal("distance")}
}
