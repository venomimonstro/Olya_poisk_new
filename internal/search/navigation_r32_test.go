package search
import("context";"strings";"testing";"github.com/venomimonstro/Olya_poisk_new/internal/document")
func TestR32AvitoSpam(t *testing.T){
 ctx:=context.WithValue(context.Background(),navigationKey{},"avito")
 spam:="Delikatesgid качество дарит удовольствие "+strings.Repeat("купить краба, купить креветку, доставка морепродуктов, китайская кухня, ",12)+"авито уссурийск"
 if !document.KeywordListTitle(spam){t.Fatal("keyword inventory accepted")}
 for _,h:=range []Hit{{Host:"delikatesgid.ru",Title:spam},{Host:"mwcar.ru",Title:"Автозапчасти в Москве — Авито",Snippet:"авито"}}{if navigationEvidence(ctx,h,Presentation{}){t.Fatal("irrelevant result",h.Host)}}
 official:=Hit{Host:"www.avito.ru",URL:"https://www.avito.ru/",Title:"Авито — объявления"}
 if !navigationEvidence(ctx,official,Presentation{})||navigationWeight(ctx,official)<=1{t.Fatal("official navigation")}
 if officialHost("avito","avito.ru.evil.org"){t.Fatal("spoof")}
 if !navigationEvidence(ctx,Hit{Host:"example.org",Title:"Как работает Авито"},Presentation{}){t.Fatal("legitimate guide")}
 if navigationQuery("авито")!="avito"||navigationQuery("авито купить телефон")!=""||ProductIntent("авито"){t.Fatal("intent")}
}
