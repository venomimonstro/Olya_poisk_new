package webmaster

import(
 "context"
 "fmt"
 "time"
 "github.com/venomimonstro/Olya_poisk_new/internal/identity"
)
type Offer struct{Product string;Limit,Amount int}
func(o Offer) Price()string{return fmt.Sprintf("%d.%02d ₽",o.Amount/100,o.Amount%100)}
type BillingOrder struct{ID,Product,State,URL string;Limit,Amount,Refunded int;Created time.Time;Until *time.Time}
func(o BillingOrder) Price()string{return fmt.Sprintf("%d.%02d ₽",o.Amount/100,o.Amount%100)}
func(o BillingOrder) StatusLabel()string{
 switch o.State{case "new":return "Подготовка оплаты";case "pending":return "Ожидает оплаты";case "paid":return "Оплачено";case "canceled":return "Отменено";case "refunded":return "Возврат / доступ приостановлен";default:return "Ручная сверка"}
}
type BillingSettings struct{Offers []Offer;Orders []BillingOrder}
func(s Store) Billing(ctx context.Context,session,project string)(BillingSettings,error){
 var out BillingSettings
 d,e:=identity.SessionDigest(session);if e!=nil||s.DB==nil||!uuidPattern.MatchString(project){return out,ErrProof}
 rows,e:=s.DB.QueryContext(ctx,"SELECT * FROM workspace.billing_offers($1,$2::uuid)",d[:],project);if e!=nil{return out,e}
 for rows.Next(){var o Offer;if e=rows.Scan(&o.Product,&o.Limit,&o.Amount);e!=nil{rows.Close();return BillingSettings{},e};out.Offers=append(out.Offers,o)}
 e=rows.Err();rows.Close();if e!=nil{return BillingSettings{},e}
 rows,e=s.DB.QueryContext(ctx,"SELECT id::text,product,monthly_limit,amount_minor,state,checkout_url,created_at,activated_until,refunded_minor FROM workspace.billing_orders($1,$2::uuid)",d[:],project);if e!=nil{return BillingSettings{},e};defer rows.Close()
 for rows.Next(){var o BillingOrder;if e=rows.Scan(&o.ID,&o.Product,&o.Limit,&o.Amount,&o.State,&o.URL,&o.Created,&o.Until,&o.Refunded);e!=nil{return BillingSettings{},e};out.Orders=append(out.Orders,o)}
 return out,rows.Err()
}
func(s Store) CreateBillingOrder(ctx context.Context,session,project,product string,limit,amount int)(string,error){
 d,e:=identity.SessionDigest(session)
 if e!=nil||s.DB==nil||!uuidPattern.MatchString(project)||(product!="site_search"&&product!="business_search")||(limit!=500&&limit!=10000&&limit!=50000)||amount<100||amount>10000000{return "",ErrProof}
 id,e:=identity.RandomUUID();if e!=nil{return "",e}
 var actual string
 e=s.DB.QueryRowContext(ctx,"SELECT workspace.create_billing_order($1,$2::uuid,$3::uuid,$4,$5,$6)::text",d[:],project,id,product,limit,amount).Scan(&actual)
 if e!=nil||!uuidPattern.MatchString(actual){if e!=nil{return "",e};return "",ErrProof};return actual,nil
}
