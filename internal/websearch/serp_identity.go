package websearch

import (
 "net/http"
 "net/url"
 "strings"
 "unicode"
)

const faviconSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 48 48"><rect width="48" height="48" rx="12" fill="#fff"/><g fill="none" stroke-width="4.4" stroke-linecap="round"><path stroke="#1566d9" d="M5 30C2 18 15 7 28 8C40 9 44 20 34 27C27 32 19 29 19 24"/><path stroke="#17a8e1" d="M43 18C46 30 33 41 20 40C8 39 4 28 14 21C21 16 29 19 29 24"/></g><circle fill="#1566d9" cx="24" cy="24" r="3.3"/></svg>`

func serveFavicon(w http.ResponseWriter,r *http.Request){
 if r.URL.RawQuery!=""||r.URL.ForceQuery{http.Error(w,"Bad request",400);return}
 w.Header().Set("Content-Type","image/svg+xml")
 w.Header().Set("Cache-Control","public, max-age=86400")
 if r.Method!=http.MethodHead{_,_=w.Write([]byte(faviconSVG))}
}

// Display only a human-readable breadcrumb. The actual hyperlink is unchanged.
// Queries/fragments may contain secrets or tracking IDs and are never shown.
func displayPath(raw string) string{
 u,e:=url.Parse(raw)
 if e!=nil||u.Host==""||u.User!=nil||(u.Scheme!="http"&&u.Scheme!="https"){return ""}
 parts:=strings.Split(strings.Trim(u.EscapedPath(),"/"),"/")
 out:=make([]string,0,3)
 for _,part:=range parts{
  if part==""{continue}
  if len(out)==3{out=append(out,"…");break}
  v,e:=url.PathUnescape(part);if e!=nil{v=part}
  v=strings.Map(func(r rune)rune{if unicode.IsControl(r)||unicode.Is(unicode.Cf,r){return -1};return r},v)
  if v==""{continue}
  rs:=[]rune(v);if len(rs)>35{v=string(rs[:35])+"…"}
  out=append(out,v)
 }
 if len(out)==0{return ""}
 return " › "+strings.Join(out," › ")
}

func siteInitial(host string) string{
 host=strings.TrimPrefix(strings.ToLower(host),"www.")
 for _,r:=range host{if unicode.IsLetter(r)||unicode.IsDigit(r){return strings.ToUpper(string(r))}}
 return "•"
}
