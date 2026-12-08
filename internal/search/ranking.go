package search

import (
 "sort"
 "strings"
 "unicode"
)

// distinctBranches prevents identical OR branches or repeated AND clauses
// from multiplying reciprocal rank. Preserve the first branch's term order
// for phrase features, and never conflate quoted and unquoted clauses.
func distinctBranches(branches [][]Term)[][]Term{
 out:=make([][]Term,0,len(branches));seen:=map[string]bool{}
 for _,branch:=range branches{
  terms:=make([]Term,0,len(branch));keys:=make([]string,0,len(branch));used:=map[Term]bool{}
  for _,t:=range branch{
   if used[t]{continue};used[t]=true;terms=append(terms,t)
   prefix:="w:";if t.Phrase{prefix="p:"};if t.Exact{prefix="e:"+prefix};keys=append(keys,prefix+t.Text)
  }
  sort.Strings(keys);key:=strings.Join(keys,"\x00")
  if !seen[key]{seen[key]=true;out=append(out,terms)}
 }
 return out
}

func rankTokens(s string)[]string{
 return strings.FieldsFunc(strings.ToLower(s),func(r rune)bool{return !unicode.IsLetter(r)&&!unicode.IsDigit(r)})
}
func coverage(wanted map[string]bool,words []string)float64{
 found:=map[string]bool{}
 for _,w:=range words{if wanted[w]{found[w]=true}}
 if len(wanted)==0{return 0};return float64(len(found))/float64(len(wanted))
}
func containsSequence(words,phrase []string)bool{
 if len(phrase)<2||len(phrase)>len(words){return false}
 for i:=0;i<=len(words)-len(phrase);i++{
  match:=true;for j,w:=range phrase{if words[i+j]!=w{match=false;break}}
  if match{return true}
 };return false
}

// qualityMultiplier is a bounded lexical reranking heuristic, not a spam
// classifier or a replacement for the engine's morphology. Only the branch
// that retrieved this hit contributes its quality adjustment.
// A title with excessive repeated query words loses the small lexical boost
// and receives a modest penalty. No result is removed by this heuristic.
func qualityMultiplier(branch []Term,h Hit)float64{
 wanted:=map[string]bool{};var sequence []string;var phrases [][]string
 for _,t:=range branch{
  words:=strings.Fields(t.Text);sequence=append(sequence,words...)
  for _,w:=range words{wanted[w]=true}
  if t.Phrase&&len(words)>1{phrases=append(phrases,words)}
 }
 title:=rankTokens(h.Title);snippet:=rankTokens(h.Snippet)
 repeats:=0;seen:=map[string]bool{}
 for _,w:=range title{if wanted[w]{if seen[w]{repeats++};seen[w]=true}}
 if len(title)>=8&&repeats>=4&&repeats*2>=len(title){return .85}
 score:=1+.10*coverage(wanted,title)+.04*coverage(wanted,snippet)
 if containsSequence(title,sequence){score+=.08}
 for _,p:=range phrases{if containsSequence(title,p){score+=.04;break}}
 return score
}
