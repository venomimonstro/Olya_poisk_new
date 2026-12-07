package rankprofile

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"
)

func fixture() Document {
	return Document{Schema: Schema, Algorithm: Algorithm, EvidenceSHA256: strings.Repeat("a", 64), Version: 7, ObservedAt: time.Now(), Scores: []Score{{"good.example", 1, 1}, {"weak.example", 0, 1}, {"unknown.example", .5, 0}}}
}
func TestProfileBoundsAndFreshness(t *testing.T) {
	d := fixture()
	p, e := New(d)
	if e != nil {
		t.Fatal(e)
	}
	if !p.Active(7, d.ObservedAt) || p.Active(8, d.ObservedAt) || p.Active(7, d.ObservedAt.Add(-time.Nanosecond)) || p.Active(7, d.ObservedAt.Add(Lifetime)) || !p.Active(7, d.ObservedAt.Add(Lifetime-time.Nanosecond)) {
		t.Fatal("freshness fence")
	}
	for host, want := range map[string]float64{"good.example": 1.03, "weak.example": .97, "unknown.example": 1, "other.example": 1} {
		if math.Abs(p.Multiplier(host)-want) > 1e-12 {
			t.Fatal(host, p.Multiplier(host), want)
		}
	}
	d.Scores[0].Authority = 0
	if p.Multiplier("good.example") != 1.03 {
		t.Fatal("mutable profile")
	}
	var nilProfile *Profile
	if nilProfile.Active(7, d.ObservedAt) || nilProfile.Multiplier("good.example") != 1 {
		t.Fatal("nil not neutral")
	}
}
func TestProfileRejectsInvalid(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Document)
	}{
		{"schema", func(d *Document) { d.Schema = 2 }}, {"algorithm", func(d *Document) { d.Algorithm = "unknown" }}, {"hash", func(d *Document) { d.EvidenceSHA256 = "bad" }}, {"version", func(d *Document) { d.Version = -1 }}, {"time", func(d *Document) { d.ObservedAt = time.Time{} }}, {"nil scores", func(d *Document) { d.Scores = nil }}, {"oversize", func(d *Document) { d.Scores = make([]Score, MaxHosts+1) }}, {"duplicate", func(d *Document) { d.Scores = append(d.Scores, d.Scores[0]) }}, {"host", func(d *Document) { d.Scores[0].Host = "https://good.example" }}, {"IP", func(d *Document) { d.Scores[0].Host = "127.0.0.1" }}, {"nan", func(d *Document) { d.Scores[0].Authority = math.NaN() }}, {"inf", func(d *Document) { d.Scores[0].Confidence = math.Inf(1) }}, {"envelope", func(d *Document) { d.Scores[0].Confidence = .1 }}, {"range", func(d *Document) { d.Scores[0].Authority = 1.1 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := fixture()
			tc.change(&d)
			if p, e := New(d); e == nil || p != nil {
				t.Fatal("invalid accepted")
			}
		})
	}
}
func TestProfileDecode(t *testing.T) {
	b, e := json.Marshal(fixture())
	if e != nil {
		t.Fatal(e)
	}
	if _, e = Decode(strings.NewReader(string(b))); e != nil {
		t.Fatal(e)
	}
	for _, v := range []string{string(b) + "{}", strings.Replace(string(b), `"schema":1`, `"extra":0,"schema":1`, 1), strings.Repeat(" ", MaxBytes+1), `null`, ``} {
		if _, e = Decode(strings.NewReader(v)); e == nil {
			t.Fatal("invalid JSON accepted")
		}
	}
}
