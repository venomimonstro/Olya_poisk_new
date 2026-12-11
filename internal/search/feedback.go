package search

import (
 "crypto/rand"
 "encoding/hex"
 "sync"
 "time"
)

const feedbackPendingLimit=8192
const feedbackHostLimit=10000
const feedbackTTL=15*time.Minute
type feedbackCount struct{Shown,Clicked uint64}
type feedbackHost [10]feedbackCount
type feedbackTicket struct{host string;pos int;expires time.Time}

// Feedback holds bounded process-local, anonymous aggregate observations.
// No query, user ID, IP, cookie or destination URL is retained. Impressions
// mean rendered links, not confirmed viewport visibility. Tickets are
// single-use and expire; this is not a proof of human or unique traffic.
type Feedback struct{
 mu sync.Mutex
 start,clean time.Time
 pending map[string]feedbackTicket
 hosts map[string]feedbackHost
 total feedbackHost
 rank bool
}
func NewFeedback(rank bool)*Feedback{return &Feedback{rank:rank}}
func(f *Feedback) rotate(now time.Time){
 if f.start.IsZero()||now.Sub(f.start)>=24*time.Hour{
  f.start=now;f.pending=make(map[string]feedbackTicket);f.hosts=make(map[string]feedbackHost);f.total=feedbackHost{};f.clean=now
 }
 if now.Sub(f.clean)>=time.Minute{
  for k,v:=range f.pending{if !now.Before(v.expires){delete(f.pending,k)}};f.clean=now
 }
}
func(f *Feedback) Issue(host string,position int,now time.Time)string{
 if f==nil||!validHost(host)||position<1||position>10{return ""}
 var raw [16]byte;if _,e:=rand.Read(raw[:]);e!=nil{return ""}
 token:=hex.EncodeToString(raw[:])
 f.mu.Lock();defer f.mu.Unlock();f.rotate(now)
 if len(f.pending)>=feedbackPendingLimit{return ""}
 h,ok:=f.hosts[host];if !ok&&len(f.hosts)>=feedbackHostLimit{return ""}
 if _,ok:=f.pending[token];ok{return ""}
 i:=position-1;h[i].Shown++;f.hosts[host]=h;f.total[i].Shown++
 f.pending[token]=feedbackTicket{host,i,now.Add(feedbackTTL)}
 return token
}
func(f *Feedback) Click(token string,now time.Time)bool{
 if f==nil||len(token)!=32{return false}
 f.mu.Lock();defer f.mu.Unlock();f.rotate(now)
 v,ok:=f.pending[token];if !ok{return false};delete(f.pending,token)
 if !now.Before(v.expires){return false}
 h:=f.hosts[v.host];h[v.pos].Clicked++;f.hosts[v.host]=h;f.total[v.pos].Clicked++;return true
}
// Multiplier remains neutral in observation mode or with insufficient
// evidence. Compare CTR against the position-specific other-host baseline,
// shrink toward it with 200 prior impressions. Maximum boost is 2%.
// This is optional experimental ranking, not a fraud-proof trust score.
func(f *Feedback) Multiplier(host string,now time.Time)float64{
 if f==nil||!f.rank{return 1}
 f.mu.Lock();defer f.mu.Unlock();f.rotate(now)
 if now.Before(f.start){return 1}
 h:=f.hosts[host];var shown,clicked uint64;expected:=0.0
 for i,c:=range h{
  other:=f.total[i];n:=other.Shown-c.Shown
  if c.Shown==0||n<500{continue}
  p:=(float64(other.Clicked-c.Clicked)+5)/(float64(n)+100)
  shown+=c.Shown;clicked+=c.Clicked;expected+=float64(c.Shown)*p
 }
 if shown<200||clicked<20||expected<5{return 1}
 prior:=200*expected/float64(shown)
 ratio:=(float64(clicked)+prior)/(expected+prior)
 if ratio<=1{return 1};if ratio>2{ratio=2}
 return 1+.02*(ratio-1)
}
func(f *Feedback) Snapshot(now time.Time)map[string]any{
 if f==nil{return nil};f.mu.Lock();defer f.mu.Unlock();f.rotate(now)
 var shown,clicked uint64;for _,v:=range f.total{shown+=v.Shown;clicked+=v.Clicked}
 return map[string]any{"rendered_links":shown,"observed_clicks":clicked,"hosts":len(f.hosts),"pending_tickets":len(f.pending),"ranking_enabled":f.rank,"window_started":f.start,"scope":"process-local; resets after 24h or restart; not unique users"}
}
