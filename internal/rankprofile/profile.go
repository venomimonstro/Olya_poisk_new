// Package rankprofile validates explicitly installed, optional link signals.
// A profile is never a publication permission or an ownership assertion.
package rankprofile

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net"
	"strings"
	"time"
)

const (
	Schema    = 1
	Algorithm = "host-independent-v2"
	MaxHosts  = 10000
	MaxBytes  = 4 << 20
	Lifetime  = time.Hour
)

var ErrInvalid = errors.New("invalid SiteRank profile")

type Score struct {
	Host       string  `json:"host"`
	Authority  float64 `json:"authority"`
	Confidence float64 `json:"confidence"`
}

type Document struct {
	Schema         int       `json:"schema"`
	Algorithm      string    `json:"algorithm"`
	EvidenceSHA256 string    `json:"evidence_sha256"`
	Version        int64     `json:"publication_version"`
	ObservedAt     time.Time `json:"observed_at"`
	Scores         []Score   `json:"scores"`
}

// Profile owns an immutable map; readers never observe partially loaded data.
type Profile struct {
	version  int64
	observed time.Time
	scores   map[string]float64
}

func validHost(h string) bool {
	if len(h) > 253 || !strings.Contains(h, ".") || net.ParseIP(h) != nil || strings.HasSuffix(h, ".local") || strings.HasSuffix(h, ".localhost") || strings.HasSuffix(h, ".internal") {
		return false
	}
	for _, label := range strings.Split(h, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}

func unit(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0 && v <= 1 }

// New validates all scores before activating any. Confidence is already
// incorporated into EffectiveAuthority by the graph calculator; validate its
// envelope rather than applying confidence twice.
func New(d Document) (*Profile, error) {
	digest, e := hex.DecodeString(d.EvidenceSHA256)
	if d.Schema != Schema || d.Algorithm != Algorithm || e != nil || len(digest) != 32 || strings.ToLower(d.EvidenceSHA256) != d.EvidenceSHA256 || d.Version < 0 || d.ObservedAt.IsZero() || d.Scores == nil || len(d.Scores) > MaxHosts {
		return nil, ErrInvalid
	}
	p := &Profile{version: d.Version, observed: d.ObservedAt, scores: make(map[string]float64, len(d.Scores))}
	for _, s := range d.Scores {
		if !validHost(s.Host) || !unit(s.Authority) || !unit(s.Confidence) || math.Abs(s.Authority-.5) > s.Confidence/2+1e-12 {
			return nil, ErrInvalid
		}
		if _, ok := p.scores[s.Host]; ok {
			return nil, ErrInvalid
		}
		p.scores[s.Host] = 1 + .06*(s.Authority-.5)
	}
	return p, nil
}

// Decode accepts one bounded JSON document and rejects unknown fields and
// trailing content. The caller must obtain it from a trusted local file.
func Decode(r io.Reader) (*Profile, error) {
	if r == nil {
		return nil, ErrInvalid
	}
	raw, e := io.ReadAll(io.LimitReader(r, MaxBytes+1))
	if e != nil || len(raw) > MaxBytes {
		return nil, ErrInvalid
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	var d Document
	if e = dec.Decode(&d); e != nil {
		return nil, ErrInvalid
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		return nil, ErrInvalid
	}
	return New(d)
}

// Active uses the same publication version as the live registry. Even a
// valid profile becomes neutral after any version change, clock reversal or
// expiry. The version is not a fingerprint of all link observations.
func (p *Profile) Active(version int64, now time.Time) bool {
	return p != nil && p.version == version && !now.Before(p.observed) && now.Sub(p.observed) < Lifetime
}

// Multiplier is only a bounded relevance adjustment, never a filter.
// Callers capture Active once for a ranking pass, then use this immutable map.
func (p *Profile) Multiplier(host string) float64 {
	if p != nil {
		if v, ok := p.scores[host]; ok {
			return v
		}
	}
	return 1
}
