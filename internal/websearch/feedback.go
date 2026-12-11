package websearch

import (
 "io"
 "mime"
 "net/http"
 "net/url"
 "time"
)

// A native browser hyperlink-audit ping. Normal external navigation is
// independent of this endpoint: no redirect or destination lookup.
func(h *Handler) recordFeedback(w http.ResponseWriter,r *http.Request){
 if len(r.URL.RawQuery)>128{w.WriteHeader(400);return}
 q,e:=url.ParseQuery(r.URL.RawQuery);if e!=nil||len(q)!=1||len(q["feedback"])!=1{w.WriteHeader(400);return}
 media,_,e:=mime.ParseMediaType(r.Header.Get("Content-Type"));if e!=nil||media!="text/ping"||r.Header.Get("Content-Encoding")!=""{w.WriteHeader(415);return}
 if site:=r.Header.Get("Sec-Fetch-Site");site!=""&&site!="same-origin"{w.WriteHeader(403);return}
 r.Body=http.MaxBytesReader(w,r.Body,16);raw,e:=io.ReadAll(r.Body);if e!=nil||string(raw)!="PING"{w.WriteHeader(400);return}
 // No distinction for unknown, expired and consumed tickets.
 h.feedback.Click(q.Get("feedback"),time.Now());w.WriteHeader(204)
}
