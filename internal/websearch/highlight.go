package websearch

import (
	"regexp"\n\t"strings"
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
	SiteIcon, SitePath string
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
	if text=="" || !utf8.ValidString(text) { return "" }
	text=templateNoise.ReplaceAllString(text," ")
	text=strings.Join(strings.Fields(text)," ")
	if text=="" { return "" }
	runes:=[]rune(text)
	const maxRunes=260
	if len(runes)<=maxRunes { return text }
	lower:=strings.ToLower(text)
	matchByte:=-1
	for word:=range words {
		if word=="" { continue }
		if p:=strings.Index(lower, strings.ToLower(word)); p>=0 && (matchByte<0 || p<matchByte) { matchByte=p }
	}
	startRune:=0
	if matchByte>0 { startRune=utf8.RuneCountInString(text[:matchByte])-55; if startRune<0 { startRune=0 } }
	endRune:=startRune+maxRunes
	if endRune>len(runes) { endRune=len(runes); startRune=endRune-maxRunes; if startRune<0 { startRune=0 } }
	fragment:=strings.TrimSpace(string(runes[startRune:endRune]))
	if startRune>0 {
		if i:=strings.IndexRune(fragment,' '); i>=0 && i<len(fragment)-1 { fragment=strings.TrimSpace(fragment[i+1:]) }
		fragment="…"+fragment
	}
	if endRune<len(runes) {
		if i:=strings.LastIndex(fragment," "); i>20 { fragment=strings.TrimSpace(fragment[:i]) }
		fragment+="…"
	}
	return fragment
}

func makeResults(hits []search.Hit, p search.Plan) []resultView {
	words := positiveWords(p)
	out := make([]resultView, 0, len(hits))
	for _, hit := range hits {
		title := hit.Title
		if strings.TrimSpace(title) == "" {
			title = hit.Host
		}
		icon, path := sitePresentation(hit.Host, hit.URL)
		out = append(out, resultView{Hit: hit, TitleParts: highlight(title, words), SnippetParts: highlight(displaySnippet(hit.Snippet, words), words), SiteIcon:icon, SitePath:path})
	}
	return out
}
