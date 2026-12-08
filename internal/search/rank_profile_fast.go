package search

import (
 "math/bits"
 "strings"
)

// qualityProfile compiles immutable query features once per retrieved branch.
// Parse bounds the query to 24 words. The legacy path preserves semantics for
// direct internal callers that supply more than 32 distinct words.
type qualityProfile struct {
 wanted map[string]uint32
 sequence []string
 phrases [][]string
 fallback []Term
}

func prepareQuality(branch []Term) qualityProfile {
 p:=qualityProfile{wanted:make(map[string]uint32)}
 for _,t:=range branch {
  words:=strings.Fields(t.Text)
  p.sequence=append(p.sequence,words...)
  for _,w:=range words {
   if _,ok:=p.wanted[w];ok {continue}
   if len(p.wanted)==32 {return qualityProfile{fallback:branch}}
   p.wanted[w]=uint32(1)<<uint(len(p.wanted))
  }
  if t.Phrase&&len(words)>1 {p.phrases=append(p.phrases,words)}
 }
 return p
}

func(p qualityProfile) score(h Hit)float64 {
 if p.fallback!=nil{return qualityMultiplier(p.fallback,h)}
 title,snippet:=rankTokens(h.Title),rankTokens(h.Snippet)
 var titleMask,snippetMask uint32
 repeats:=0
 for _,w:=range title{
  mask:=p.wanted[w]
  if mask==0{continue}
  if titleMask&mask!=0{repeats++}
  titleMask|=mask
 }
 if len(title)>=8&&repeats>=4&&repeats*2>=len(title){return .85}
 for _,w:=range snippet{snippetMask|=p.wanted[w]}
 var titleCoverage,snippetCoverage float64
 if n:=len(p.wanted);n>0{
  titleCoverage=float64(bits.OnesCount32(titleMask))/float64(n)
  snippetCoverage=float64(bits.OnesCount32(snippetMask))/float64(n)
 }
 score:=1+.10*titleCoverage+.04*snippetCoverage
 if containsSequence(title,p.sequence){score+=.08}
 for _,phrase:=range p.phrases{if containsSequence(title,phrase){score+=.04;break}}
 return score
}
