package search

import "context"

const (
	PageSize = 10
	MaxPages = 5
)

// PageResult describes a bounded ranked window, not a corpus-wide total.
// HasNext is true only when the current authorized window contains another hit.
type PageResult struct {
	SearchResult
	HasNext bool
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
		p, err := Parse(q)
		if err != nil {
			return nil, err
		}
		return e.executeWithCache(ctx, p, "", PageSize*MaxPages, true)
	}
	var result SearchResult
	var err error
	if page == 1 {
		result, err = searchWithLexicon(ctx, raw, run,e.lexicon)
	} else {
		result.Hits, err = run(ctx, raw)
	}
	if err != nil {
		return PageResult{}, err
	}
	start := (page - 1) * PageSize
	if start >= len(result.Hits) {
		result.Hits = nil
		return PageResult{SearchResult: result}, nil
	}
	end := start + PageSize
	hasNext := end < len(result.Hits) && page < MaxPages
	if end > len(result.Hits) {
		end = len(result.Hits)
	}
	// Copy only the displayed page, not the backing array of all candidates.
	result.Hits = append([]Hit(nil), result.Hits[start:end]...)
 if e.presentation!=nil{result.Hits=e.enrichPresentation(ctx,raw,result.Hits)}
	return PageResult{SearchResult: result, HasNext: hasNext}, nil
}
