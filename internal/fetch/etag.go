package fetch

import (
 "net/http"
 "strings"
)

// StrongETag is the conservative ASCII subset of an HTTP entity tag.
// Never forward wildcard, weak, list-valued or control-bearing validators.
func StrongETag(s string)bool{
 if len(s)<2||len(s)>512||s[0]!='"'||s[len(s)-1]!='"'{return false}
 for i:=1;i<len(s)-1;i++{if s[i]<0x21||s[i]>0x7e||s[i]=='"'{return false}}
 return true
}

// ResponseETag accepts only an unambiguous validator from a stable fetch
// profile. Unknown Vary dimensions or no-store disable conditional reuse.
func ResponseETag(h http.Header)string{
 tags:=h.Values("ETag");if len(tags)!=1||!StrongETag(tags[0]){return ""}
 for _,v:=range h.Values("Vary"){
  for _,part:=range strings.Split(v,","){if !strings.EqualFold(strings.TrimSpace(part),"Accept-Encoding"){return ""}}
 }
 for _,v:=range h.Values("Cache-Control"){
  for _,part:=range strings.Split(v,","){
   name,_,_:=strings.Cut(strings.TrimSpace(part),"=");if strings.EqualFold(strings.TrimSpace(name),"no-store"){return ""}
  }
 }
 return tags[0]
}
