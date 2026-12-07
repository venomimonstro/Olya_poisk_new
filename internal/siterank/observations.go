package siterank

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"sort"
	"strings"

	"github.com/venomimonstro/Olya_poisk_new/internal/registry"
)

const (
	MaxObservedLinks = 256
	MaxTargetOrigins = 16
)

// SelectOrigins reduces already filtered HTML links to a bounded, deterministic
// sample of exact origins. No URL paths, query strings, anchors or link text
// survive. These are unverified observations, not crawl or publication grants.
func SelectOrigins(source string, links []string) ([]string, error) {
	normalized, err := registry.Normalize(source)
	if err != nil || normalized != source || len(links) > MaxObservedLinks {
		return nil, errors.New("invalid link observation")
	}
	base, err := url.Parse(normalized)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, MaxTargetOrigins)
	if !dnsHost(base.Hostname()) {
		return out, nil
	}
	seen := make(map[string]bool)
	for _, raw := range links {
		n, err := registry.Normalize(raw)
		if err != nil {
			continue
		}
		u, err := url.Parse(n)
		if err != nil || !dnsHost(u.Hostname()) || u.Hostname() == base.Hostname() {
			continue
		}
		target := u.Scheme + "://" + u.Host
		if !seen[target] {
			seen[target] = true
			out = append(out, target)
		}
	}
	// Use a site-level seed so identical sitewide links do not gain additional
	// chances merely because more pages from the same origin were crawled.
	seed := base.Scheme + "://" + base.Host + "\x00"
	sort.Slice(out, func(i, j int) bool {
		a, b := sha256.Sum256([]byte(seed+out[i])), sha256.Sum256([]byte(seed+out[j]))
		if a == b {
			return out[i] < out[j]
		}
		return string(a[:]) < string(b[:])
	})
	if len(out) > MaxTargetOrigins {
		out = out[:MaxTargetOrigins]
	}
	sort.Strings(out)
	return out, nil
}

func dnsHost(host string) bool {
	return net.ParseIP(host) == nil && strings.Contains(host, ".") &&
		!strings.HasSuffix(host, ".localhost") && !strings.HasSuffix(host, ".local") &&
		!strings.HasSuffix(host, ".internal")
}

// WriteObservation participates in the caller's existing ingestion transaction.
// A successful full fetch replaces the previous observation even if no links
// remain or the content revision is reused. It must run before lease completion.
func WriteObservation(ctx context.Context, tx *sql.Tx, documentID, revisionID int64, source string, links []string) error {
	if tx == nil || documentID <= 0 || revisionID <= 0 {
		return errors.New("invalid link observation transaction")
	}
	origins, err := SelectOrigins(source, links)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(origins)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO corpus.link_observations(document_id,revision_id,target_origins,observed_at)
 VALUES($1,$2,$3::jsonb,clock_timestamp()) ON CONFLICT(document_id) DO UPDATE
 SET revision_id=excluded.revision_id,target_origins=excluded.target_origins,observed_at=excluded.observed_at`, documentID, revisionID, string(encoded))
	return err
}
