package prediction

import (
 "context"
 "errors"
 "sort"
 "time"

 "github.com/venomimonstro/Olya_poisk_new/internal/crawlpolicy"
)
// Trace is a dense independently observed daily revision sequence.
// Equal adjacent versions mean unchanged content at the daily sampling
// boundary; intervening changes are unknown. No sparse-log interpolation.
type Trace struct{
 ID int64 `json:"id"`
 Origin int64 `json:"origin"`
 Kind string `json:"kind"`
 Versions []int64 `json:"versions"`
}
type ReplayStats struct{
 Requests int `json:"requests"`
 Changed int `json:"changed_or_first"`
 First int `json:"first"`
 StalePageDays int64 `json:"stale_page_days"`
 UnknownPageDays int64 `json:"unknown_page_days"`
 TotalPageDays int64 `json:"total_page_days"`
}
type ReplayReport struct{
 Baseline ReplayStats `json:"baseline"`
 Candidate ReplayStats `json:"candidate"`
 Pages int `json:"pages"`
 Days int `json:"days"`
 DailyBudget int `json:"daily_budget"`
}
type replayState struct{last,due int;version int64;interval time.Duration;profile Profile}
type groupID struct{origin int64;kind string}
func Replay(ctx context.Context,traces []Trace,budget int)(ReplayReport,error){
 var report ReplayReport
 if len(traces)==0||len(traces)>1000||budget<1||budget>len(traces){return report,errors.New("invalid replay dimensions")}
 days:=len(traces[0].Versions)
 if days<30||days>366{return report,errors.New("invalid trace duration")}
 seen:=map[int64]bool{}
 for _,t:=range traces{
  if t.ID<=0||t.Origin<=0||seen[t.ID]||!Class(t.Kind)||len(t.Versions)!=days{return report,errors.New("invalid trace")}
  seen[t.ID]=true
  for _,v:=range t.Versions{if v<=0{return report,errors.New("missing daily ground truth")}}
 }
 simulate:=func(apply bool)(ReplayStats,error){
  states:=make([]replayState,len(traces));for i:=range states{states[i].last=-1}
  groups:=map[groupID]Profile{};groupDay:=map[groupID]int{}
  out:=ReplayStats{TotalPageDays:int64(len(traces)*days)}
  for day:=0;day<days;day++{
   if e:=ctx.Err();e!=nil{return out,e}
   due:=make([]int,0,len(states))
   for i,s:=range states{if s.due<=day{due=append(due,i)}}
   sort.Slice(due,func(i,j int)bool{a,b:=due[i],due[j];if states[a].due!=states[b].due{return states[a].due<states[b].due};return traces[a].ID<traces[b].ID})
   if len(due)>budget{due=due[:budget]}
   for _,i:=range due{
    s,t:=&states[i],traces[i];v:=t.Versions[day];had:=s.last>=0;changed:=had&&s.version!=v
    out.Requests++;if !had{out.First++};if !had||changed{out.Changed++}
    base:=crawlpolicy.NextSuccessfulRefresh(s.interval,had,!changed)
    next:=base
    if apply{
     k:=groupID{t.Origin,t.Kind};g:=groups[k]
     if day-groupDay[k]>120{g=Profile{}}
     if had{
      gap:=time.Duration(day-s.last)*Day
      if gap>TTL{s.profile=Profile{}}else{
       var e error;s.profile,e=s.profile.Observe(gap,changed);if e!=nil{return out,e};g,e=g.Observe(gap,changed);if e!=nil{return out,e}
      }
     }
     groups[k]=g;groupDay[k]=day
     var e error;next,e=Recommend(base,s.profile,g,t.Kind,changed,0);if e!=nil{return out,e}
    }
    // Round up to daily resolution; no simulated 304 or manual seeds.
    s.interval=next;s.last=day;s.version=v;s.due=day+int((next+Day-1)/Day)
   }
   for i,s:=range states{
    if s.last<0{out.UnknownPageDays++}else if s.version!=traces[i].Versions[day]{out.StalePageDays++}
   }
  }
  return out,nil
 }
 a,e:=simulate(false);if e!=nil{return report,e};b,e:=simulate(true);if e!=nil{return report,e}
 return ReplayReport{Baseline:a,Candidate:b,Pages:len(traces),Days:days,DailyBudget:budget},nil
}
