package websearch

import (
 "net/url"
 "strings"
 "unicode/utf8"
)

// Site presentation is local, not a favicon fetch or an extra network request.
// Never show query strings or fragments in the breadcrumb.
func sitePresentation(host, raw string) (string, string) {
 letter := "·"
 if host != "" {
  label := strings.TrimPrefix(host, "www.")
  if label != "" {
   r, _ := utf8.DecodeRuneInString(label)
   if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' { letter = strings.ToUpper(string(r)) }
  }
 }
 u, err := url.Parse(raw)
 if err != nil || u.Hostname() != host || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") { return letter, "" }
 path := strings.Trim(u.EscapedPath(), "/")
 if len(path) > 100 { path = strings.TrimRight(path[:100], "%") + "…" }
 if path == "" { return letter, "" }
 return letter, " / " + strings.ReplaceAll(path, "/", " / ")
}

// DraftQuery permits exactly one nonempty bounded UTF-8 query; caller must
// still apply its search grammar and authentication before any paid request.
func draftQuery(raw string) (string, bool) {
 if len(raw) > 4096 { return "", false }
 values, err := url.ParseQuery(raw)
 if err != nil || len(values) != 1 || len(values["q"]) != 1 { return "", false }
 q := strings.TrimSpace(values.Get("q"))
 if q == "" || len(q) > 1024 || !utf8.ValidString(q) || utf8.RuneCountInString(q) > 256 || strings.ContainsAny(q, "\x00\r\n") { return "", false }
 return q, true
}
