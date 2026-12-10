package search

import "context"

const (
	PageSize = 10
	MaxPages = 10
)

// PageResult describes a bounded ranked window, not a corpus-wide total.
// HasNext is true only when the current authorized window contains another hit.
type PageResult struct {
	SearchResult
	HasNext bool
	// AvailablePages is the observed authorized window, not a corpus count.
	AvailablePages int
}

// SearchPage is an anonymous web-search API. Existing exact and property-
// scoped API calls retain their ten-hit contract. Every page recomputes the
// same bounded ranking and checks the current publication snapshot again.
// The short-lived cache saves only retrieval batches, not ranked results.
func (e *Engine) SearchPage(ctx context.Context, raw string, page int) (PageResult, error) {
	if page < 1 || page > MaxPages {
		return PageResult{}, ErrQuery
	}
	run := func(ctx context.Context, q string) ([]Hit, error) {
		p, err := ParseWeb(q)
		if err != nil {
			return nil, err
		}
		return e.executeWithCache(ctx, p, "", PageSize*MaxPages, true)
	}
	lex:=e.lexicon;if e.webVocabulary!=nil{lex=e.webVocabulary.Get(lex)}
 result, err := searchWebQuery(context.WithValue(ctx,engineObjectGateKey{},true),raw,run,lex)
	if err != nil {
		return PageResult{}, err
	}
	available := (len(result.Hits)+PageSize-1)/PageSize
	start := (page - 1) * PageSize
	if start >= len(result.Hits) {
		result.Hits = nil
		return PageResult{SearchResult: result, AvailablePages: available}, nil
	}
	end := start + PageSize
	hasNext := end < len(result.Hits) && page < MaxPages
	if end > len(result.Hits) {
		end = len(result.Hits)
	}
	// Copy only the displayed page, not the backing array of all candidates.
	result.Hits = append([]Hit(nil), result.Hits[start:end]...)

	return PageResult{SearchResult: result, HasNext: hasNext, AvailablePages: available}, nil
}
