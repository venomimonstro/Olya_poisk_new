package archlab

import "errors"

// CompareTopK compares ranked revision IDs from two engine runs on an
// identical snapshot. Agreement is not a relevance or policy guarantee.
type Agreement struct{ Common, ExactPosition, K int }

func CompareTopK(baseline,candidate []uint64,k int)(Agreement,error){
 if k<1||k>100||len(baseline)>k||len(candidate)>k{return Agreement{},errors.New("invalid result window")}
 seen:=make(map[uint64]bool,len(baseline));other:=make(map[uint64]bool,len(candidate))
 for _,id:=range baseline{if id==0||seen[id]{return Agreement{},errors.New("invalid baseline ID")};seen[id]=true}
 a:=Agreement{K:k}
 for i,id:=range candidate{
  if id==0||other[id]{return Agreement{},errors.New("invalid candidate ID")};other[id]=true
  if seen[id]{a.Common++};if i<len(baseline)&&baseline[i]==id{a.ExactPosition++}
 }
 return a,nil
}
