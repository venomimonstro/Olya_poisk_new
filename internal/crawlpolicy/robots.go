package crawlpolicy

import (
 "errors"
 "net/url"
 "time"
 "strings"
 "unicode/utf8"
)

const MaxRobotsBytes = 512 << 10
const maxRules = 4096
const maxRuleOctets = 4096

type robotsRule struct {
 pattern []uint16
 allow bool
 specificity int
 end bool
}
type robotsGroup struct {
 agents []string
 rules []robotsRule
 hasRule bool
 delay time.Duration
 invalidDelay bool
}
type Robots struct {
 rules []robotsRule
 Sitemaps []string
 CrawlDelay time.Duration
}

func hexNibble(c byte)(byte,bool){
 switch {
 case c>='0'&&c<='9':return c-'0',true
 case c>='a'&&c<='f':return c-'a'+10,true
 case c>='A'&&c<='F':return c-'A'+10,true
 }
 return 0,false
}
func unreserved(c byte)bool{
 return c>='a'&&c<='z'||c>='A'&&c<='Z'||c>='0'&&c<='9'||strings.ContainsRune("-._~",rune(c))
}
// Normalize octets: percent-encoded unreserved ASCII equals literal ASCII.
// Encoded reserved characters remain distinct from literal delimiters.
// Non-ASCII UTF-8 bytes compare equally to their percent-encoded form.
func octets(s string,pattern bool)([]uint16,error){
 out:=make([]uint16,0,len(s))
 for i:=0;i<len(s);i++{
  c:=s[i]
  if c=='%'{
   if i+2>=len(s){return nil,errors.New("invalid percent escape")}
   a,x:=hexNibble(s[i+1]);b,y:=hexNibble(s[i+2]);if !x||!y{return nil,errors.New("invalid percent escape")}
   c=a*16+b;i+=2
   if c<128&&!unreserved(c){out=append(out,256+uint16(c));continue}
  }else if pattern&&c=='*'{out=append(out,512);continue}
  out=append(out,uint16(c))
 }
 return out,nil
}

// ParseRobots selects all exact product-token groups, falling back to '*'
// only if none match. Excess complexity fails closed at the caller.
func ParseRobots(body []byte,agent string)(*Robots,error){
 if agent==""||len(body)>MaxRobotsBytes||!utf8.Valid(body){return nil,errors.New("invalid robots input")}
 agent=strings.ToLower(agent)
 bodyText:=strings.TrimPrefix(string(body),"\uFEFF")
 groups:=[]robotsGroup{}
 var g robotsGroup
 result:= &Robots{}
 rules:=0
 flush:=func(){if len(g.agents)>0{groups=append(groups,g)};g=robotsGroup{}}
 for _,line:=range strings.Split(bodyText,"\n"){
  line,_,_=strings.Cut(line,"#")
  name,val,ok:=strings.Cut(line,":");if !ok{continue}
  name=strings.ToLower(strings.TrimSpace(name));val=strings.TrimSpace(val)
  switch name{
  case "user-agent":
   if g.hasRule{flush()}
   if val!=""&&len(val)<=128{g.agents=append(g.agents,strings.ToLower(val))}
  case "allow","disallow":
   if len(g.agents)==0{continue}
   g.hasRule=true
   if val==""{continue}
   if len(val)>maxRuleOctets||rules>=maxRules{return nil,errors.New("robots rule limit")}
   if !strings.HasPrefix(val,"/"){continue}
   end:=strings.HasSuffix(val,"$");if end{val=strings.TrimSuffix(val,"$")}
   p,e:=octets(val,true);if e!=nil{return nil,e}
   spec:=0
   for _,v:=range p{if v!=512{spec++}}
   g.rules=append(g.rules,robotsRule{p,name=="allow",spec,end});rules++
  case "crawl-delay":
   if len(g.agents)==0{continue}
   g.hasRule=true
   d,ok:=parseCrawlDelay(val);if !ok{g.invalidDelay=true}else if d>g.delay{g.delay=d}
  case "sitemap":
   if len(val)>0&&len(val)<=4096&&len(result.Sitemaps)<64{result.Sitemaps=append(result.Sitemaps,val)}
  }
 }
 flush()
 exact:=false
 for _,g:=range groups{for _,a:=range g.agents{if a==agent{exact=true}}}
 for _,g:=range groups{
  for _,a:=range g.agents{
   if (exact&&a==agent)||(!exact&&a=="*"){if g.invalidDelay{return nil,errors.New("unsupported robots crawl-delay")};result.rules=append(result.rules,g.rules...);if g.delay>result.CrawlDelay{result.CrawlDelay=g.delay};break}
  }
 }
 return result,nil
}

// match uses bounded greedy wildcard matching. The shared work budget makes
// pathological rules fail closed rather than monopolize a worker.
func match(p,s []uint16,end bool,work *int)(bool,error){
 i,j,star,retry:=0,0,-1,0
 for{
  *work--
  if *work<0{return false,errors.New("robots match work limit")}
  if j==len(p)&&(!end||i==len(s)){return true,nil}
  if j<len(p)&&p[j]==512{star=j;j++;retry=i;continue}
  if i<len(s)&&j<len(p)&&p[j]==s[i]{i++;j++;continue}
  if star>=0&&retry<len(s){retry++;i=retry;j=star+1;continue}
  return false,nil
 }
}

// Allowed evaluates path plus query; fragment is never sent. Errors deny.
func(r *Robots) Allowed(u *url.URL)(bool,error){
 if r==nil||u==nil{return false,errors.New("missing robots policy")}
 path:=u.EscapedPath();if path==""{path="/"}
 if u.RawQuery!=""||u.ForceQuery{path+="?"+u.RawQuery}
 if len(path)>4096{return false,errors.New("robots target too long")}
 s,e:=octets(path,false);if e!=nil{return false,e}
 best:=-1;allowed:=true;work:=2000000
 for _,rule:=range r.rules{
  ok,e:=match(rule.pattern,s,rule.end,&work);if e!=nil{return false,e}
  if ok&&(rule.specificity>best||rule.specificity==best&&rule.allow){
   best=rule.specificity;allowed=rule.allow
  }
 }
 return allowed,nil
}
