package olychat
import("strings";"context";"database/sql";"fmt";"github.com/venomimonstro/Olya_poisk_new/internal/ai")
type Tier struct{Name,Model string;Limit,Min,Max int}
func(s Settings) Tier(registered,pro bool)Tier{
 if registered&&pro{return Tier{"PRO",fallbackModel(s.ProModel,s.Model),s.ProLimit,s.ProMin,s.ProMax}}
 if registered{return Tier{"LITE",fallbackModel(s.LiteModel,s.Model),s.Account,s.LiteMin,s.LiteMax}}
 return Tier{"FREE",s.Model,s.Guest,s.FreeMin,s.FreeMax}
}
func fallbackModel(x,y string)string{if x==""{return y};return x}
func(s Settings) ValidTiers()bool{
 if s.ProLimit<0||s.ProLimit>1000||s.PriceMinor<100||s.PriceMinor>10000000{return false}
 for _,t:=range []Tier{s.Tier(false,false),s.Tier(true,false),s.Tier(true,true)}{
 if t.Min<0||t.Min>t.Max||t.Max<100||t.Max>4000{return false}
 if _,e:=ai.NewPolza(strings.Repeat("x",32),t.Model);e!=nil{return false}
 };return true
}
type ProOrder struct{ID,State,URL string;Amount int}
func(a *App) proStatus(ctx context.Context,v Visitor)(bool,ProOrder,error){
 var active bool;var o ProOrder
 if !v.Registered{return false,o,nil}
 if e:=a.DB.QueryRowContext(ctx,"SELECT ai.chat_pro_active($1)",v.Session).Scan(&active);e!=nil{return false,o,e}
 e:=a.DB.QueryRowContext(ctx,"SELECT id::text,state,checkout_url,amount_minor FROM ai.chat_pro_latest($1)",v.Session).Scan(&o.ID,&o.State,&o.URL,&o.Amount)
 if e==sql.ErrNoRows{e=nil};return active,o,e
}
func minorRub(n int)string{return fmt.Sprintf("%d.%02d",n/100,n%100)}
