package billing

import(
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "io"
 "log"
 "net/http"
 "time"
)
type Worker struct{DB *sql.DB;Client *Client}
const selectOrder=`SELECT id::text,coalesce(project_id::text,''),product,monthly_limit,amount_minor,state,coalesce(provider_id,''),created_at,refunded_minor FROM commercial.orders`
func scanOrder(row *sql.Row)(Order,error){
 var o Order;e:=row.Scan(&o.ID,&o.Project,&o.Product,&o.Limit,&o.Amount,&o.State,&o.Provider,&o.Created,&o.Refunded);return o,e
}
// One short transaction per provider observation. Source row remains locked
// during the bounded request; crash retries reuse the exact order UUID.
func(w Worker) Step(ctx context.Context)(bool,error){
 if w.DB==nil||w.Client==nil{return false,ErrInvalid}
 ctx,cancel:=context.WithTimeout(ctx,9*time.Second);defer cancel()
 tx,e:=w.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return false,e};defer tx.Rollback()
 o,e:=scanOrder(tx.QueryRowContext(ctx,selectOrder+` WHERE due_at<=clock_timestamp() AND
 (state IN ('new','pending','paid') OR state IN ('review','refunded') AND provider_id IS NOT NULL) ORDER BY due_at,id LIMIT 1 FOR UPDATE SKIP LOCKED`))
 if errors.Is(e,sql.ErrNoRows){return false,nil};if e!=nil{return false,e}
 if o.Provider==""&&time.Since(o.Created)>12*time.Hour{
  if _,e=tx.ExecContext(ctx,"SELECT commercial.record_payment($1::uuid,NULL,'review','',$2)",o.ID,o.Refunded);e!=nil{return false,e};return true,tx.Commit()
 }
 var p Payment
 if o.Provider==""{p,e=w.Client.Create(ctx,o)}else{p,e=w.Client.Get(ctx,o.Provider)}
 if e!=nil{
  if _,e=tx.ExecContext(ctx,"UPDATE commercial.orders SET due_at=clock_timestamp()+interval '2 minutes' WHERE id=$1::uuid",o.ID);e!=nil{return false,e};return true,tx.Commit()
 }
 n,e:=w.Client.Validate(o,p)
 if e!=nil{
  var id any;if o.Provider!=""{id=o.Provider}
  if _,e=tx.ExecContext(ctx,"SELECT commercial.record_payment($1::uuid,$2,'review','',$3)",o.ID,id,o.Refunded);e!=nil{return false,e};if _,e=tx.ExecContext(ctx,"UPDATE commercial.orders SET due_at=clock_timestamp()+interval '12 hours' WHERE id=$1::uuid",o.ID);e!=nil{return false,e};return true,tx.Commit()
 }
 // A held successful payment must not activate later without explicit recovery.
 if o.State=="review"&&p.Status=="succeeded"&&n==0{
  if _,e=tx.ExecContext(ctx,"UPDATE commercial.orders SET due_at='infinity'::timestamptz WHERE id=$1::uuid",o.ID);e!=nil{return false,e};return true,tx.Commit()
 }
 targetURL:="";if p.Status=="pending"{targetURL=p.Confirmation.URL}
 if _,e=tx.ExecContext(ctx,"SELECT commercial.record_payment($1::uuid,$2,$3,$4,$5)",o.ID,p.ID,p.Status,targetURL,n);e!=nil{return false,e}
 // Old paid orders, refunded and manual-review records need only periodic
 // reconciliation, with webhook wake-up available for fresh observations.
 if _,e=tx.ExecContext(ctx,`UPDATE commercial.orders SET due_at='infinity'::timestamptz WHERE id=$1::uuid AND (state IN ('review','refunded') OR state='paid' AND activated_until<=clock_timestamp())`,o.ID);e!=nil{return false,e}
 return true,tx.Commit()
}
func(w Worker) Run(ctx context.Context)error{
 timer:=time.NewTicker(10*time.Second);defer timer.Stop()
 for{
  for i:=0;i<4;i++{worked,e:=w.Step(ctx);if e!=nil{if ctx.Err()!=nil{return nil};log.Print("billing reconciliation failed; inspect protected diagnostics");break};if !worked{break}}
  select{case <-ctx.Done():return nil;case <-timer.C:}
 }
}
// Webhooks are hints only; no payment amount, state, or URL is trusted.
func(w Worker) Webhook()http.Handler{
 slots:=make(chan struct{},2)
 return http.HandlerFunc(func(rw http.ResponseWriter,r *http.Request){
  rw.Header().Set("Cache-Control","no-store")
  if r.URL.Path!="/billing/webhook"||r.URL.RawQuery!=""||r.URL.ForceQuery{rw.WriteHeader(404);return}
  if r.Method!="POST"{rw.WriteHeader(405);return}
  select{case slots<-struct{}{}:defer func(){<-slots}();default:rw.WriteHeader(429);return}
  r.Body=http.MaxBytesReader(rw,r.Body,16384)
  var event struct{Event string `json:"event"`;Object struct{ID string `json:"id"`;PaymentID string `json:"payment_id"`} `json:"object"`}
  d:=json.NewDecoder(r.Body);var extra any
  if d.Decode(&event)!=nil||d.Decode(&extra)!=io.EOF{rw.WriteHeader(400);return}
  id:=event.Object.ID
  switch event.Event{case "payment.succeeded","payment.canceled":case "refund.succeeded":id=event.Object.PaymentID;default:rw.WriteHeader(200);return}
  if !paymentID.MatchString(id){rw.WriteHeader(400);return}
  ctx,cancel:=context.WithTimeout(r.Context(),3*time.Second);defer cancel()
  if _,e:=w.DB.ExecContext(ctx,"SELECT commercial.wake_payment($1)",id);e!=nil{rw.WriteHeader(503);return};rw.WriteHeader(200)
 })
}
// Recovery of an ambiguous creation requires an operator-supplied provider
// ID, independently fetched and matched to the order metadata and amount.
func(w Worker) Recover(ctx context.Context,orderID,providerID string)error{
 if !paymentID.MatchString(orderID)||!paymentID.MatchString(providerID){return ErrInvalid}
 ctx,cancel:=context.WithTimeout(ctx,9*time.Second);defer cancel()
 tx,e:=w.DB.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelReadCommitted});if e!=nil{return e};defer tx.Rollback()
 o,e:=scanOrder(tx.QueryRowContext(ctx,selectOrder+" WHERE id=$1::uuid FOR UPDATE",orderID));if e!=nil{return e}
 if o.State!="review"||o.Provider!=""&&o.Provider!=providerID{return ErrInvalid}
 p,e:=w.Client.Get(ctx,providerID);if e!=nil{return e}
 n,e:=w.Client.Validate(o,p);if e!=nil{return e}
 target:="";if p.Status=="pending"{target=p.Confirmation.URL}
 if _,e=tx.ExecContext(ctx,"SELECT commercial.record_payment($1::uuid,$2,$3,$4,$5)",o.ID,p.ID,p.Status,target,n);e!=nil{return e};return tx.Commit()
}
