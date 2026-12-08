package archlab

import (
 "net/http"
 "strings"
 "time"
)

// LastModifiedHint is a scheduling hint only. It never authorizes HTTP 304
// reuse, publication, or a request that has not passed the transport gate.
func LastModifiedHint(h http.Header, observed time.Time) (time.Time, bool) {
 if observed.IsZero() { return time.Time{}, false }
 for _, value := range h.Values("Vary") {
  for _, part := range strings.Split(value, ",") {
   if !strings.EqualFold(strings.TrimSpace(part), "Accept-Encoding") { return time.Time{}, false }
  }
 }
 for _, value := range h.Values("Cache-Control") {
  for _, part := range strings.Split(value, ",") {
   name, _, _ := strings.Cut(strings.TrimSpace(part), "=")
   if strings.EqualFold(strings.TrimSpace(name), "no-store") { return time.Time{}, false }
  }
 }
 parse := func(key string) (time.Time, bool) {
  values := h.Values(key)
  if len(values) != 1 || len(values[0]) != len(http.TimeFormat) { return time.Time{}, false }
  t, err := http.ParseTime(values[0])
  return t, err == nil && t.UTC().Format(http.TimeFormat) == values[0]
 }
 modified, ok := parse("Last-Modified")
 date, validDate := parse("Date")
 if !ok || !validDate || modified.After(date) || date.After(observed) || observed.Sub(date) > 5*time.Minute { return time.Time{}, false }
 return modified, true
}
