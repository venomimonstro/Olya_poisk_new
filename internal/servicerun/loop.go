// Package servicerun provides bounded, cancellable service loops.
// A step must respect its context; no detached work or silent panic recovery.
package servicerun

import (
 "context"
 "errors"
 "sync"
 "time"
)

type Step func(context.Context)(bool,error)
type Config struct{
 Busy,Idle,Timeout,MaxBackoff time.Duration
}
type State struct{
 Attempts,Failures,ConsecutiveFailures uint64
 LastSuccess time.Time
 Running bool
}
type Loop struct{
 cfg Config
 step Step
 mu sync.RWMutex
 state State
}
func NewLoop(cfg Config,step Step)(*Loop,error){
 if step==nil||cfg.Busy<10*time.Millisecond||cfg.Idle<cfg.Busy||cfg.Timeout<10*time.Millisecond||cfg.Timeout>time.Minute||cfg.MaxBackoff<cfg.Idle||cfg.MaxBackoff>time.Minute{return nil,errors.New("invalid loop configuration")}
 return &Loop{cfg:cfg,step:step},nil
}
func(l *Loop) State()State{l.mu.RLock();defer l.mu.RUnlock();return l.state}
func(l *Loop) Run(ctx context.Context)error{
 l.mu.Lock()
 if l.state.Running{l.mu.Unlock();return errors.New("loop already running")}
 l.state.Running=true;l.mu.Unlock()
 defer func(){l.mu.Lock();l.state.Running=false;l.mu.Unlock()}()
 backoff:=l.cfg.Idle
 for ctx.Err()==nil{
  c,cancel:=context.WithTimeout(ctx,l.cfg.Timeout)
  worked,e:=l.step(c);expired:=c.Err();cancel()
  if ctx.Err()!=nil{return nil}
  if e==nil&&expired!=nil{e=expired}
  delay:=l.cfg.Idle
  l.mu.Lock()
  l.state.Attempts++
  if e!=nil{
   l.state.Failures++;l.state.ConsecutiveFailures++
   delay=backoff
   if backoff>=l.cfg.MaxBackoff/2{backoff=l.cfg.MaxBackoff}else{backoff*=2}
  }else{
   l.state.ConsecutiveFailures=0;l.state.LastSuccess=time.Now();backoff=l.cfg.Idle
   if worked{delay=l.cfg.Busy}
  }
  l.mu.Unlock()
  timer:=time.NewTimer(delay)
  select{case <-ctx.Done():timer.Stop();return nil;case <-timer.C:}
 }
 return nil
}
