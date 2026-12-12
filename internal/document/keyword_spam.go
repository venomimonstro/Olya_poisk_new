package document

import (
 "strings"
 "unicode/utf8"
)

// KeywordListTitle detects extreme SEO keyword inventories, not merely
// long descriptive titles. A normal article or product name is not blocked
// on length alone. Use the same signal at ingestion and on old revisions.
func KeywordListTitle(title string) bool {
 if utf8.RuneCountInString(title)<240{return false}
 words:=strings.Fields(qualityWords(title))
 if len(words)<35{return false}
 commas:=strings.Count(title,",")+strings.Count(title,";")+strings.Count(title,"|")
 if commas>=10 && commas*3>=len(words)/2{return true}
 counts:=map[string]int{}
 for _,w:=range words{if utf8.RuneCountInString(w)>=4{counts[w]++}}
 repeated,heavy:=0,0
 for _,n:=range counts{if n>=3{repeated+=n};if n>=5{heavy++}}
 return heavy>=2&&repeated*3>=len(words)
}
