package frontier

import(
 "context"
 "errors"
 "time"
 "github.com/venomimonstro/Olya_poisk_new/internal/crawlrun"
 "github.com/venomimonstro/Olya_poisk_new/internal/frontierhint"
)

// ClaimStore retains all trusted Store methods (permit, ETag, discovery,
// sitemap). Only the frequency of empty claims changes.
type ClaimStore struct{
 Store
 gate *frontierhint.EmptyGate[crawlrun.Lease]
}
func NewClaimStore(s Store)(*ClaimStore,error){
 if s.DB==nil{return nil,errors.New("frontier unavailable")}
 g,e:=frontierhint.NewEmptyGate[crawlrun.Lease](250*time.Millisecond);if e!=nil{return nil,e}
 return &ClaimStore{Store:s,gate:g},nil
}
func(s *ClaimStore) Claim(ctx context.Context)(*crawlrun.Lease,error){return s.gate.Claim(ctx,s.Store.Claim)}
type BatchStore struct{Store; Limit int}
func(s BatchStore) RequeueDue(ctx context.Context)(bool,error){n,e:=s.Store.RequeueBatch(ctx,s.Limit);return n>0,e}
