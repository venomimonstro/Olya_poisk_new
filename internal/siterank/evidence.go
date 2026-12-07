package siterank

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
)

// DiagnosticAlgorithm identifies the scoring profile, not a trust verdict.
const DiagnosticAlgorithm = "host-independent-v2"

// independentEdges removes repeated directed edges and reciprocal pairs.
// This deliberately conservative diagnostic does not treat reciprocity as
// proof of abuse. Genuine partner links can also be excluded.
func independentEdges(ctx context.Context, edges []Edge) ([]Edge, int, error) {
	seen := make(map[Edge]struct{}, len(edges))
	for i, e := range edges {
		if i%4096 == 0 && ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}
		if e.From != e.To {
			seen[e] = struct{}{}
		}
	}
	out := make([]Edge, 0, len(seen))
	reciprocal := 0
	for e := range seen {
		if _, ok := seen[Edge{From: e.To, To: e.From}]; ok {
			reciprocal++
			continue
		}
		out = append(out, e)
	}
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	return out, reciprocal, nil
}

// evidenceDigest fingerprints the canonical raw snapshot evidence (including
// excluded nodes and reciprocal edges). It is not a signature, a database
// version, or a freshness token. Clock and observation time are separate.
// nodes must already be validated and sorted by ID by Evaluate.
func evidenceDigest(nodes []OriginNode, edges []Edge) (string, error) {
	sorted := append([]Edge{}, edges...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].From == sorted[j].From {
			return sorted[i].To < sorted[j].To
		}
		return sorted[i].From < sorted[j].From
	})
	unique := sorted[:0]
	for _, e := range sorted {
		if len(unique) == 0 || unique[len(unique)-1] != e {
			unique = append(unique, e)
		}
	}
	if nodes == nil {
		nodes = []OriginNode{}
	}
	h := sha256.New()
	// Fixed struct and encoding; never serialize a map or rely on its iteration.
	err := json.NewEncoder(h).Encode(struct {
		Algorithm string       `json:"algorithm"`
		Nodes     []OriginNode `json:"nodes"`
		Edges     []Edge       `json:"edges"`
	}{DiagnosticAlgorithm, nodes, unique})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
