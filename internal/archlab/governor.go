package archlab

import (
 "errors"
 "math"
)

// ResourceSample uses host-normalized pressure and disk reserve fractions.
// Valid is set only when a complete fresh sample has been validated upstream.
type ResourceSample struct{
 Valid bool
 CPU, Memory, IO, DiskFree, SearchP95MS float64
}
type Governor struct{ Workers, Maximum, Healthy int }

// Step is a shadow recommendation, never a runtime actuator. Zero workers
// means pause optional background starts, not critical revocation/recovery.
func(g Governor) Step(s ResourceSample)(Governor,error){
 if g.Maximum<1||g.Maximum>32||g.Workers<0||g.Workers>g.Maximum||g.Healthy<0||g.Healthy>2{return Governor{},errors.New("invalid governor state")}
 for _,v:=range []float64{s.CPU,s.Memory,s.IO,s.DiskFree,s.SearchP95MS}{if math.IsNaN(v)||math.IsInf(v,0)||v<0{s.Valid=false}}
 if s.CPU>1||s.Memory>1||s.IO>1||s.DiskFree>1{s.Valid=false}
 if !s.Valid||s.DiskFree<.15{g.Workers=0;g.Healthy=0;return g,nil}
 if s.CPU>=.85||s.Memory>=.85||s.IO>=.2||s.SearchP95MS>=400{
  g.Workers/=2;g.Healthy=0;return g,nil
 }
 if s.CPU<=.60&&s.Memory<=.65&&s.IO<=.05&&s.DiskFree>=.25&&s.SearchP95MS<=250{
  g.Healthy++;if g.Healthy==3{if g.Workers<g.Maximum{g.Workers++};g.Healthy=0}
 }else{g.Healthy=0}
 return g,nil
}
