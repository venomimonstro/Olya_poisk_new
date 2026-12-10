package crawlpolicy

import (
 "errors"
 "time"
)

// ObservationPlan applies only to trusted, independently checked observations.
// Noindex/access restrictions and missing pages are hidden immediately, but
// remain eligible for a later explicit fresh crawl. Manual bans are separate.
type ObservationPlan struct {
 Hide bool
 Retry bool
 Delay time.Duration
}

func PlanObservation(kind string, attempts int)(ObservationPlan,error){
 if attempts<1||attempts>5{return ObservationPlan{},errors.New("invalid attempt count")}
 switch kind{
 case "denied":return ObservationPlan{Hide:true,Delay:24*time.Hour},nil
 case "restricted":return ObservationPlan{Hide:true,Delay:7*24*time.Hour},nil
 case "missing":return ObservationPlan{Hide:true,Delay:6*time.Hour},nil
 case "gone":return ObservationPlan{Hide:true,Delay:30*24*time.Hour},nil
 case "quality_rejected":return ObservationPlan{Hide:true,Delay:7*24*time.Hour},nil
 case "budget_deferred":return ObservationPlan{Retry:true,Delay:time.Hour},nil
 case "pacing_deferred":return ObservationPlan{Retry:true,Delay:time.Minute},nil
 case "retry","not_modified":
  // Unsolicited or unproven 304 cannot confirm freshness. Proven 304
  // completion follows the separately fenced revision validation path.
  return ObservationPlan{Retry:true,Delay:time.Duration(1<<(attempts-1))*15*time.Minute},nil
 default:return ObservationPlan{},errors.New("unsupported non-content observation")
 }
}
