package search
import "time"
// Small tie-break for recently discovered pages; no recrawl-date boost.
// Unknown, future and old observations stay neutral.
func freshnessMultiplier(first,now time.Time)float64{
 if first.IsZero()||first.After(now){return 1}
 age:=now.Sub(first)
 if age<=7*24*time.Hour{return 1.04}
 if age<=30*24*time.Hour{return 1.02}
 return 1
}
