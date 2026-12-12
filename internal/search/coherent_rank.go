package search

import (
 "context"
 "net/url"
 "strings"
 "github.com/venomimonstro/Olya_poisk_new/internal/document"
)

// Coherent matches in one title/heading outrank a collection of isolated
// mentions. All signals are local to the already authorized revision.
func coherentCoverage(terms, words []string) float64 {
 if len(terms)==0{return 0}
 n:=0
 for _,q:=range terms{for _,w:=range words{if topicMatch(q,w){n++;break}}}
 return float64(n)/float64(len(terms))
}
func coherentTitle(s string) bool {
 return usefulText(s,3,200)&&!navigationNoise(s)&&!document.KeywordListTitle(s)
}
func coherentWeight(ctx context.Context,p Plan,h Hit,m Presentation) float64 {
 brand,_:=ctx.Value(navigationKey{}).(string)
 if officialHost(brand,h.Host){return 4}
 best:=0.0
 path:="";if u,e:=url.Parse(h.URL);e==nil{path=u.Path}
 for _,terms:=range topicalTerms(p){
  if len(terms)==0{continue}
  title,heading,support,route:=0.0,0.0,0.0,0.0
  for _,s:=range []string{h.Title,m.Title}{
   if coherentTitle(s){if v:=coherentCoverage(terms,rankTokens(s));v>title{title=v}}
  }
  // Legacy merged heading strings aren't evidence of a coherent phrase.
  hp,_:=document.ParseHeadingProfile(m.HeadingProfile)
  headingCount:=0;for _,n:=range hp.Counts{headingCount+=n}
  if strings.Contains(m.Headings," | ")||headingCount==1{
   for _,s:=range strings.Split(m.Headings," | "){if coherentTitle(s){if v:=coherentCoverage(terms,rankTokens(s));v>heading{heading=v}}}
  }
  for _,s:=range []string{h.Snippet,m.Snippet,m.Description}{if usefulText(s,15,1000)&&!navigationNoise(s)&&!document.KeywordListTitle(s){if v:=coherentCoverage(terms,rankTokens(s));v>support{support=v}}}
  route=coherentCoverage(terms,rankTokens(path))
  v:=0.55+2.4*title*title+1.25*heading*heading+0.65*route*route+0.35*support
  if title==1{v+=1.5}
  if title<.5&&heading<.5&&route<.5{v*=.45}
  if v>best{best=v}
 }
 if best==0{return 1}
 return best
}
