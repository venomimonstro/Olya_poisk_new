package websearch

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/venomimonstro/Olya_poisk_new/internal/search"
)

// textPart is ordinary text, not template.HTML. The template supplies the
// only markup, so even hostile snippets are escaped in both kinds of span.
type textPart struct {
	Text  string
	Match bool
}

type resultView struct {
	search.Hit
	TitleParts, SnippetParts []textPart
	SiteIcon, SitePath, FeedbackURL string
}

func positiveWords(p search.Plan) map[string]bool {
	words := make(map[string]bool)
	for _, branch := range p.Branches {
		for _, term := range branch {
			for _, word := range strings.Fields(term.Text) {
				words[word] = true
			}
		}
	}
	return words
}

func highlight(text string, words map[string]bool) []textPart {
	// Bounds match the engine's limits; this helper does not alter source text.
	// Limit markup independently of the number of repeated query words.
	if len(words) == 0 || len(text) > 8192 || !utf8.ValidString(text) {
		return []textPart{{Text: text}}
	}
	parts := make([]textPart, 0, 8)
	start, last, matches := -1, 0, 0
	flush := func(end int) {
		if start < 0 {
			return
		}
		if matches < 32 && words[strings.ToLower(text[start:end])] {
			if last < start {
				parts = append(parts, textPart{Text: text[last:start]})
			}
			parts = append(parts, textPart{Text: text[start:end], Match: true})
			last = end
			matches++
		}
		start = -1
	}
	for i, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if start < 0 {
				start = i
			}
		} else {
			flush(i)
		}
		if matches == 32 {
			break
		}
	}
	if matches < 32 {
		flush(len(text))
	}
	if last < len(text) {
		parts = append(parts, textPart{Text: text[last:]})
	}
	return parts
}

var templateNoise = regexp.MustCompile(`\{\{[^{}]{0,256}\}\}`)

func displaySnippet(text string, words map[string]bool) string {
 if !utf8.ValidString(text){return ""}
 text=strings.Map(func(r rune)rune{if unicode.IsControl(r)||unicode.Is(unicode.Cf,r){if unicode.IsSpace(r){return ' '};return -1};return r},text)
 text=strings.Join(strings.Fields(templateNoise.ReplaceAllString(text," "))," ")
 if text==""{return ""}
 const maxRunes=230
 runes:=[]rune(text)
 if len(runes)<=maxRunes{return text}
 best:="";bestScore:=-1
 start:=0
 for i,r:=range runes{
  if r!='.'&&r!='!'&&r!='?'&&r!='…'&&i!=len(runes)-1{continue}
  if i+1<len(runes)&&!unicode.IsSpace(runes[i+1]){continue}
  sentence:=strings.TrimSpace(string(runes[start:i+1]));start=i+1
  n:=len([]rune(sentence));if n<25||n>maxRunes{continue}
  score:=0;seen:=map[string]bool{}
  for _,w:=range strings.FieldsFunc(strings.ToLower(sentence),func(r rune)bool{return !unicode.IsLetter(r)&&!unicode.IsDigit(r)}){
   if words[w]&&!seen[w]{seen[w]=true;score++}
  }
  if score>bestScore{best,bestScore=sentence,score}
 }
 if bestScore>0{return best}
 lower:=[]rune(strings.ToLower(text))
 at:=-1
 for word:=range words{q:=[]rune(strings.ToLower(word));if len(q)==0{continue};for i:=0;i+len(q)<=len(lower);i++{if string(lower[i:i+len(q)])==string(q){if at<0||i<at{at=i};break}}}
 from:=0;if at>60{from=at-60}
 end:=from+maxRunes;if end>len(runes){end=len(runes);from=end-maxRunes}
 fragment:=strings.TrimSpace(string(runes[from:end]))
 if from>0{if i:=strings.IndexRune(fragment,' ');i>=0&&i<len(fragment)-1{fragment=strings.TrimSpace(fragment[i+1:])};fragment="…"+fragment}
 if end<len(runes){if i:=strings.LastIndex(fragment," ");i>20{fragment=strings.TrimSpace(fragment[:i])};fragment+="…"}
 if rs:=[]rune(fragment);len(rs)>maxRunes{fragment=strings.TrimSpace(string(rs[:maxRunes-1]))+"…"}
 return fragment
}

func makeResults(hits []search.Hit, p search.Plan) []resultView {
	words := positiveWords(p)
	out := make([]resultView, 0, len(hits))
	for _, hit := range hits {
		title := displayTitle(hit.Title)
		if strings.TrimSpace(title) == "" {
			title = hit.Host
		}
		icon, path := sitePresentation(hit.Host, hit.URL)
		out = append(out, resultView{Hit: hit, TitleParts: highlight(title, words), SnippetParts: snippetParts(hit.Snippet, words), SiteIcon:icon, SitePath:path})
	}
	return out
}

func displayTitle(raw string)string{
 raw=strings.Join(strings.Fields(templateNoise.ReplaceAllString(raw," "))," ")
 raw=strings.Map(func(r rune)rune{if unicode.IsControl(r)||unicode.Is(unicode.Cf,r){return -1};return r},raw)
 const max=110
 rs:=[]rune(raw);if len(rs)<=max{return raw}
 cut:=string(rs[:max-1])
 if i:=strings.LastIndex(cut," ");i>len(cut)/2{cut=cut[:i]}
 return strings.TrimSpace(cut)+"…"
}
func snippetParts(raw string,words map[string]bool)[]textPart{
 s:=displaySnippet(raw,words);if s==""{return nil};return highlight(s,words)
}
