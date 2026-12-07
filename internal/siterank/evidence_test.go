package siterank

import (
	"context"
	"encoding/hex"
	"reflect"
	"testing"
	"time"
)

func TestReciprocalLinksNeutral(t *testing.T) {
	s := Snapshot{Version: 1, ObservedAt: time.Now(), Origins: []OriginNode{{1, "https://one.example", 100}, {2, "http://one.example", 100}, {3, "https://two.example", 100}, {4, "https://three.example", 100}}, Edges: []Edge{{1, 3}, {2, 3}, {3, 2}, {3, 1}, {1, 3}, {1, 2}}}
	got, e := Evaluate(context.Background(), s)
	if e != nil || got.RawHostEdges != 2 || got.ReciprocalEdges != 2 || got.Edges != 0 || got.Algorithm != DiagnosticAlgorithm {
		t.Fatal(got, e)
	}
	for _, v := range got.Scores {
		if v.Authority != .5 || v.Inlinks != 0 || v.Confidence != 0 {
			t.Fatal(v)
		}
	}
	s.Edges = append(s.Edges, Edge{4, 3})
	got, e = Evaluate(context.Background(), s)
	if e != nil || got.RawHostEdges != 3 || got.Edges != 1 || got.Scores[2].Inlinks != 1 || got.Scores[2].Authority <= .5 {
		t.Fatal(got, e)
	}
}

func TestEvidenceFingerprint(t *testing.T) {
	s := Snapshot{Version: 1, ObservedAt: time.Now(), Origins: []OriginNode{{1, "https://one.example", 10}, {2, "https://two.example", 20}}, Edges: []Edge{{1, 2}, {2, 1}}}
	a, e := Evaluate(context.Background(), s)
	if e != nil {
		t.Fatal(e)
	}
	digest, e := hex.DecodeString(a.EvidenceSHA256)
	if e != nil || len(digest) != 32 {
		t.Fatal(a.EvidenceSHA256, e)
	}
	s.Origins[0], s.Origins[1] = s.Origins[1], s.Origins[0]
	s.Edges[0], s.Edges[1] = s.Edges[1], s.Edges[0]
	s.Edges = append(s.Edges, s.Edges[0])
	b, e := Evaluate(context.Background(), s)
	if e != nil || !reflect.DeepEqual(a, b) {
		t.Fatal(a, b, e)
	}
	s.Version++
	s.ObservedAt = s.ObservedAt.Add(time.Second)
	b, e = Evaluate(context.Background(), s)
	if e != nil || a.EvidenceSHA256 != b.EvidenceSHA256 {
		t.Fatal(a, b, e)
	}
	s.Origins[0].ObservedPages++
	b, e = Evaluate(context.Background(), s)
	if e != nil || a.EvidenceSHA256 == b.EvidenceSHA256 {
		t.Fatal(a, b, e)
	}
	s.Origins[0].ObservedPages--
	s.Edges = []Edge{{1, 2}}
	b, e = Evaluate(context.Background(), s)
	if e != nil || a.EvidenceSHA256 == b.EvidenceSHA256 {
		t.Fatal(a, b, e)
	}
}

func TestIndependentEdgesCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, e := independentEdges(ctx, []Edge{{1, 2}}); e != context.Canceled {
		t.Fatal(e)
	}
}
