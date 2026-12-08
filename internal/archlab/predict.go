package archlab

import (
 "errors"
 "math"
 "time"
)

// ChangeProfile is a bounded shadow model for successful, authoritative
// observations only. It estimates a daily change hazard, not a crawl permit.
// State is deliberately not persisted or used to change production scheduling.
type ChangeProfile struct {
 Samples uint16
 DailyHazard float64
}

const day = 24*time.Hour

func (p ChangeProfile) valid() bool {
 return p.Samples<=64 && !math.IsNaN(p.DailyHazard) && !math.IsInf(p.DailyHazard,0) && p.DailyHazard>=0 && p.DailyHazard<=1 && (p.Samples!=0 || p.DailyHazard==0)
}

// Observe uses a damped estimate from changed/not-changed comparisons. Multiple
// changes between observations are unknown, so this is a heuristic, not MLE.
func (p ChangeProfile) Observe(interval time.Duration, changed bool) (ChangeProfile,error) {
 if !p.valid() || interval<day || interval>120*day { return ChangeProfile{},errors.New("invalid comparison") }
 sample:=0.0
 if changed { sample=1/interval.Hours()*24 }
 if p.Samples==0 { p.DailyHazard=0.05 }
 p.DailyHazard=0.8*p.DailyHazard+0.2*sample
 if p.Samples<64 { p.Samples++ }
 return p,nil
}

// Recommend targets roughly 30% change probability with a bounded interval.
// Four observations are needed; otherwise retain the existing scheduler's
// proposed interval. Demand is intentionally absent until anti-abuse calibration.
func (p ChangeProfile) Recommend(baseline time.Duration) (time.Duration,error) {
 if !p.valid() || baseline<day || baseline>120*day { return 0,errors.New("invalid profile or baseline") }
 if p.Samples<4 { return baseline,nil }
 days:=120.0
 if p.DailyHazard>0 { days=math.Min(days,-math.Log(0.7)/p.DailyHazard) }
 proposal:=time.Duration(math.Max(1,days)*float64(day))
 // Shadow proposal can move by at most a factor of two per comparison.
 if proposal<baseline/2 { proposal=baseline/2 }
 if proposal>baseline*2 { proposal=baseline*2 }
 if proposal<day { proposal=day }
 if proposal>120*day { proposal=120*day }
 return proposal,nil
}
