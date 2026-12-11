package governor

import("math";"time")

type Sample struct{Valid bool; CPU,Memory,IO,DiskFree,SearchP95MS,SearchError float64; FreeBytes uint64; At time.Time}
type State struct{Limit,Healthy int; Last time.Time; Reason string}
const Reserve uint64=2<<30
func Decide(previous State,s Sample,maximum int,now time.Time)State{
 stop:=func(reason string)State{return State{Last:now,Reason:reason}}
 if maximum<1||maximum>15||previous.Limit<0||previous.Limit>maximum||previous.Healthy<0||previous.Healthy>2{return stop("invalid_state")}
 if !s.Valid||s.At.IsZero()||s.At.After(now)||now.Sub(s.At)>15*time.Second||!previous.Last.IsZero()&&!s.At.After(previous.Last){return stop("invalid_sample")}
 for _,v:=range []float64{s.CPU,s.Memory,s.IO,s.DiskFree,s.SearchError,s.SearchP95MS}{if math.IsNaN(v)||math.IsInf(v,0)||v<0{return stop("invalid_sample")}}
 if s.CPU>1||s.Memory>1||s.IO>1||s.DiskFree>1||s.SearchError>1{return stop("invalid_sample")}
 if s.FreeBytes<Reserve||s.DiskFree<.15{return stop("disk_reserve")}
 g:=previous;g.Last=s.At
 if s.CPU>=.85||s.Memory>=.85||s.IO>=.20||s.SearchP95MS>=500||s.SearchError>=.05{
  g.Limit/=2;g.Healthy=0;g.Reason="pressure";return g
 }
 if s.CPU<=.60&&s.Memory<=.65&&s.IO<=.05&&s.DiskFree>=.25&&s.FreeBytes>=2*Reserve&&s.SearchP95MS<=300&&s.SearchError==0{
  if !previous.Last.IsZero()&&s.At.Sub(previous.Last)>15*time.Second{g.Healthy=0}
  g.Healthy++;if g.Healthy==3{if g.Limit<maximum{g.Limit++};g.Healthy=0};g.Reason="healthy";return g
 }
 g.Healthy=0;g.Reason="hold";return g
}
