package siterank

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestEvaluateHostAliases(t *testing.T) {
	s := Snapshot{Version: 5, ObservedAt: time.Now(), Origins: []OriginNode{{4, "https://b.example", 20}, {2, "http://a.example", 30}, {1, "https://a.example", 10}, {3, "https://c.example", 20}}, Edges: []Edge{{1, 2}, {2, 1}, {1, 4}, {2, 4}, {3, 4}, {3, 4}}}
	got, e := Evaluate(context.Background(), s)
	if e != nil {
		t.Fatal(e)
	}
	if got.Hosts != 3 || got.Edges != 2 || len(got.Scores) != 4 || got.Scores[0].Authority != got.Scores[1].Authority || got.Scores[3].Inlinks != 2 || got.Scores[3].Authority <= .5 {
		t.Fatal(got)
	}
	s.Origins[0], s.Origins[3] = s.Origins[3], s.Origins[0]
	s.Edges[0], s.Edges[4] = s.Edges[4], s.Edges[0]
	again, e := Evaluate(context.Background(), s)
	if e != nil || !reflect.DeepEqual(got, again) {
		t.Fatal(again, e)
	}
}
func TestEvaluateRejectsIncomplete(t *testing.T) {
	now := time.Now()
	base := Snapshot{Version: 1, ObservedAt: now, Origins: []OriginNode{{1, "https://a.example", 1}}}
	for _, s := range []Snapshot{
		{Version: -1, ObservedAt: now},
		{Version: 1, ObservedAt: now, Origins: []OriginNode{{1, "https://a.example/", 1}}},
		{Version: 1, ObservedAt: now, Origins: []OriginNode{{1, "https://a.example", -1}}},
		{Version: 1, ObservedAt: now, Origins: []OriginNode{{1, "https://a.example", 1}, {1, "https://b.example", 1}}},
		{Version: 1, ObservedAt: now, Origins: []OriginNode{{1, "https://a.example", 1}, {2, "https://a.example", 1}}},
		{Version: 1, ObservedAt: now, Origins: base.Origins, Edges: []Edge{{1, 2}}},
	} {
		if _, e := Evaluate(context.Background(), s); e == nil {
			t.Fatal("accepted invalid snapshot", s)
		}
	}
	base.Edges = make([]Edge, SnapshotMaxEdges+1)
	if _, e := Evaluate(context.Background(), base); !errors.Is(e, ErrSnapshotCapacity) {
		t.Fatal(e)
	}
	c, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := Evaluate(c, Snapshot{ObservedAt: now}); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}
func TestEvaluateEmpty(t *testing.T) {
	got, e := Evaluate(context.Background(), Snapshot{Version: 0, ObservedAt: time.Now()})
	if e != nil || got.Hosts != 0 || got.Scores == nil || len(got.Scores) != 0 {
		t.Fatal(got, e)
	}
}

func TestEvaluateExcludesNonDNS(t *testing.T) {
	s := Snapshot{ObservedAt: time.Now(), Origins: []OriginNode{{1, "http://127.0.0.1", 1}, {2, "https://a.example", 1}}, Edges: []Edge{{1, 2}}}
	got, e := Evaluate(context.Background(), s)
	if e != nil || got.ExcludedOrigins != 1 || got.Hosts != 1 || got.Edges != 0 || len(got.Scores) != 1 || got.Scores[0].Authority != .5 {
		t.Fatal(got, e)
	}
}
