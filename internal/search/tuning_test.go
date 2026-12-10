package search
import "testing"
func TestPurchaseIntent(t *testing.T){
 p,_:=Parse("купить bmw x5")
 good:=Hit{Title:"Купить BMW X5 в Москве",URL:"https://example.org/cars/bmw-x5"}
 news:=Hit{Title:"BMW X5 — обзор",URL:"https://example.org/news/bmw-x5"}
 other:=Hit{Title:"Купить Toyota",URL:"https://example.org/cars/toyota"}
 if purchaseEvidence(p,good)!=1||purchaseEvidence(p,news)!=0||purchaseEvidence(p,other)!=0{t.Fatal("intent")}
}
