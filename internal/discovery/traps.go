package discovery
import("net/url";"strings")
 // Automatic expansion only: never mutate or reject explicit operator seeds.
 // Repeated identical consecutive route blocks and encoded separators
 // commonly generate unbounded paths. Avoid generic date/product heuristics.
func trapPath(u *url.URL,p string)bool{
 escaped:=strings.ToLower(u.EscapedPath())
 if strings.Contains(escaped,"%2f")||strings.Contains(escaped,"%5c")||strings.Contains(p,"//")||strings.ContainsRune(p,'\\'){return true}
 parts:=strings.Split(strings.Trim(p,"/"),"/")
 for _,v:=range parts{if v=="."||v==".."||strings.HasPrefix(v,";jsessionid=")||strings.Contains(v,";jsessionid="){return true}}
 for i:=0;i+2<len(parts);i++{if parts[i]!=""&&parts[i]==parts[i+1]&&parts[i]==parts[i+2]{return true}}
 for i:=0;i+3<len(parts);i++{if parts[i]!=""&&parts[i+1]!=""&&parts[i]==parts[i+2]&&parts[i+1]==parts[i+3]{return true}}
 return false
}
