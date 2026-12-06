// Package crawlpolicy contains deterministic, bounded scheduling heuristics.
package crawlpolicy
import (
 "math"
 "time"
)
func unit(v float64)float64{if math.IsNaN(v)||v<0{return 0};if v>1{return 1};return v}
type Signals struct{ Importance,Yield,Novelty,Demand,Freshness,Age,Gap,Latency,Bytes,Processing,Failure float64 }
func Priority(s Signals)float64{
 v:=.20*unit(s.Importance)+.20*unit(s.Yield)+.15*unit(s.Novelty)+.15*unit(s.Demand)+.10*unit(s.Freshness)+.10*unit(s.Age)+.10*unit(s.Gap)
 c:=.35*unit(s.Latency)+.25*unit(s.Bytes)+.20*unit(s.Processing)+.20*unit(s.Failure)
 return v/(.5+c)
}
func Yield(accepted,completed uint64)float64{
 if accepted>completed{accepted=completed}
 return (float64(accepted)+2)/(float64(completed)+4)
}
// RefreshInterval adapts only after successful validation of document state.
func RefreshInterval(previous,min,max time.Duration,changed bool)time.Duration{
 if min<=0||max<min{return 0}
 if previous<min{previous=min};if previous>max{previous=max}
 factor:=1.3;if changed{factor=.6}
 n:=float64(previous)*factor
 if n>=float64(max){return max};if n<=float64(min){return min};return time.Duration(n)
}
