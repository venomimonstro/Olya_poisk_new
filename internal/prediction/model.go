// Package prediction implements versioned, bounded scheduling estimates.
// It does not establish crawl or publication permission.
package prediction

import (
 "errors"
 "math"
 "time"
)
const Day=24*time.Hour
const TTL=120*Day
const MaxInterval=60*Day
type Mode string
const(Off Mode="";Shadow Mode="shadow";Apply Mode="apply")
func(m Mode)Valid()bool{return m==Off||m==Shadow||m==Apply}
type Profile struct{Samples int;Hazard float64}
func(p Profile)Valid()bool{return p.Samples>=0&&p.Samples<=64&&!math.IsNaN(p.Hazard)&&!math.IsInf(p.Hazard,0)&&p.Hazard>=0&&p.Hazard<=1&&(p.Samples!=0||p.Hazard==0)}
// Sample measures observed revision changes, not true intervening changes.
func(p Profile) Observe(gap time.Duration,changed bool)(Profile,error){
 if !p.Valid()||gap<Day||gap>TTL{return Profile{},errors.New("invalid comparison")}
 x:=0.0;if changed{x=float64(Day)/float64(gap)}
 if p.Samples==0{p.Hazard=.05}
 p.Hazard=.8*p.Hazard+.2*x
 if p.Samples<64{p.Samples++}
 return p,nil
}
func Class(s string)bool{switch s{case "unknown","article","product","service","local_business","organization":return true};return false}
// Recommend uses a conservative page estimate once enough evidence exists.
// A sparse page may borrow a site-class prior only to shorten, never extend.
// A change, product page, or reviewed demand may never be used to slow a crawl.
// The baseline itself remains authoritative in shadow mode.
func Recommend(base time.Duration,page,group Profile,kind string,changed bool,demand int)(time.Duration,error){
 if base<Day||base>TTL||!page.Valid()||!group.Valid()||!Class(kind)||demand<0||demand>100{return 0,errors.New("invalid prediction")}
 target:=func(p Profile)time.Duration{if p.Hazard<=0{return MaxInterval};return time.Duration(math.Min(60,math.Max(1,-math.Log(.7)/p.Hazard))*float64(Day))}
 next:=base
 if page.Samples>=4{next=target(page)}else if group.Samples>=8&&target(group)<next{next=target(group)}
 if changed&&next>base{next=base}
 if demand>0{next=time.Duration(float64(next)*(1-.25*float64(demand)/100))}
 // Limit changes relative to baseline, except for the hard age ceiling.
 if next<base/2{next=base/2};if next>base*2{next=base*2}
 if kind=="product"&&next>14*Day{next=14*Day}
 if next>MaxInterval{next=MaxInterval};if next<Day{next=Day}
 if changed&&next>base{next=base}
 return next.Truncate(time.Second),nil
}
