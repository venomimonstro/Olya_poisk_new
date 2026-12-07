package siterank

import (
	"sort"

	"github.com/venomimonstro/Olya_poisk_new/internal/rankprofile"
)

// RankingDocument creates a separately versioned activation artifact from
// a completed diagnostic. It does not install or activate the artifact.
func RankingDocument(d Diagnostic) (rankprofile.Document, error) {
	if d.Algorithm != DiagnosticAlgorithm || len(d.Scores) > SnapshotMaxOrigins {
		return rankprofile.Document{}, rankprofile.ErrInvalid
	}
	out := rankprofile.Document{
		Schema: rankprofile.Schema, Algorithm: d.Algorithm,
		EvidenceSHA256: d.EvidenceSHA256, Version: d.Version,
		ObservedAt: d.ObservedAt, Scores: []rankprofile.Score{},
	}
	hosts := make(map[string]rankprofile.Score)
	for _, s := range d.Scores {
		v := rankprofile.Score{Host: s.Host, Authority: s.Authority, Confidence: s.Confidence}
		if old, ok := hosts[s.Host]; ok && old != v {
			return rankprofile.Document{}, rankprofile.ErrInvalid
		}
		hosts[s.Host] = v
	}
	if len(hosts) != d.Hosts {
		return rankprofile.Document{}, rankprofile.ErrInvalid
	}
	for _, s := range hosts {
		out.Scores = append(out.Scores, s)
	}
	sort.Slice(out.Scores, func(i, j int) bool { return out.Scores[i].Host < out.Scores[j].Host })
	if _, err := rankprofile.New(out); err != nil {
		return rankprofile.Document{}, err
	}
	return out, nil
}
