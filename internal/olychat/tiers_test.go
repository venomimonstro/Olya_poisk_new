package olychat
import "testing"
func TestTierSelection(t *testing.T){s:=Settings{Model:"free/model",LiteModel:"lite/model",ProModel:"pro/model",Guest:3,Account:10,ProLimit:30,FreeMax:1000,LiteMax:2000,ProMax:4000,PriceMinor:29900};if !s.ValidTiers()||s.Tier(false,true).Name!="FREE"||s.Tier(true,false).Model!="lite/model"||s.Tier(true,true).Limit!=30{t.Fatal(s)};s.ProMin=5000;if s.ValidTiers(){t.Fatal("bad limit")}}
