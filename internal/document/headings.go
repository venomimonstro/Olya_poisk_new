package document

import (
 "errors"
 "strconv"
 "strings"
)

// HeadingProfile describes observed start tags, not a reconstructed DOM.
// Zero value means an older extraction profile without these observations.
type HeadingProfile struct {
 Observed bool
 Counts [6]int
 Skips int
 last int
}

// Add records a heading in document order. Descending into a deeper level
// by more than one is a review hint, not an indexing violation.
func (p *HeadingProfile) Add(level int) {
 if level<1 || level>6 { return }
 p.Observed=true
 p.Counts[level-1]++
 if p.last!=0 && level>p.last+1 { p.Skips++ }
 p.last=level
}

func (p HeadingProfile) Encode()(string,error){
 total:=0
 for _,n:=range p.Counts {
  if n<0||n>200000{return "",errors.New("invalid heading count")}
  total+=n
 }
 if total>200000||p.Skips<0||p.Skips>total||p.Skips>0&&p.Skips>=total||!p.Observed&&(total!=0||p.Skips!=0){return "",errors.New("invalid heading profile")}
 if !p.Observed{return "",nil}
 parts:=[]string{"v1"}
 for _,n:=range p.Counts{parts=append(parts,strconv.Itoa(n))}
 parts=append(parts,strconv.Itoa(p.Skips))
 return strings.Join(parts,":"),nil
}

// ParseHeadingProfile accepts only the exact canonical representation.
func ParseHeadingProfile(raw string)(HeadingProfile,error){
 var p HeadingProfile
 if raw==""{return p,nil}
 if len(raw)>51{return p,errors.New("invalid heading profile size")}
 parts:=strings.Split(raw,":")
 if len(parts)!=8||parts[0]!="v1"{return p,errors.New("invalid heading profile version")}
 p.Observed=true
 for i:=0;i<7;i++{
  n,e:=strconv.Atoi(parts[i+1]);if e!=nil||n<0||n>200000{return HeadingProfile{},errors.New("invalid heading value")}
  if i<6{p.Counts[i]=n}else{p.Skips=n}
 }
 canonical,e:=p.Encode();if e!=nil||canonical!=raw{return HeadingProfile{},errors.New("invalid heading profile")}
 return p,nil
}
