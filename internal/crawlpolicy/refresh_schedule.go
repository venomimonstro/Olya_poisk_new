package crawlpolicy

import "time"

const FirstRefresh = 30*24*time.Hour
const MinRefresh = 24*time.Hour
const MaxRefresh = 120*24*time.Hour

// NextSuccessfulRefresh distinguishes a first observation from a changed
// or unchanged revision. The initial limits are conservative defaults.
func NextSuccessfulRefresh(previous time.Duration,hadRevision,reused bool)time.Duration{
 if !hadRevision{return FirstRefresh}
 return RefreshInterval(previous,MinRefresh,MaxRefresh,!reused)
}
