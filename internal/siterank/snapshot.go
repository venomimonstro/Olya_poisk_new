package siterank

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"sort"
	"time"

	"github.com/venomimonstro/Olya_poisk_new/internal/registry"
	"golang.org/x/net/publicsuffix"
)

// The diagnostic profile deliberately sits below the algorithm's hard caps.
// Exceeding either cap fails the entire snapshot rather than silently biasing it.
const (
	SnapshotMaxOrigins = 10000
	SnapshotMaxEdges   = 100000
)

var ErrSnapshotCapacity = errors.New("link snapshot capacity exceeded")

type OriginNode struct {
	ID            int64
	Origin        string
	ObservedPages int64
}

type Snapshot struct {
	Version    int64
	ObservedAt time.Time
	Origins    []OriginNode
	Edges      []Edge
}

type OriginScore struct {
	OriginID   int64   `json:"origin_id"`
	Host       string  `json:"host"`
	Authority  float64 `json:"authority"`
	Confidence float64 `json:"confidence"`
	Inlinks    int     `json:"inlinks"`
}

type Diagnostic struct {
	Algorithm       string        `json:"algorithm"`
	EvidenceSHA256  string        `json:"evidence_sha256"`
	RawHostEdges    int           `json:"raw_unique_group_edges"`
	ReciprocalEdges int           `json:"excluded_reciprocal_edges"`
	Version         int64         `json:"publication_version"`
	ObservedAt      time.Time     `json:"observed_at"`
	Hosts           int           `json:"hosts"`
	Groups int `json:"registrable_groups"`
	ExcludedOrigins int           `json:"excluded_origins"`
	Edges           int           `json:"unique_group_edges"`
	Iterations      int           `json:"iterations"`
	Residual        float64       `json:"residual"`
	Scores          []OriginScore `json:"scores"`
}

// LoadSnapshot reads both node and edge evidence in one read-only MVCC
// transaction. The transaction is released before CPU-intensive calculation.
func LoadSnapshot(ctx context.Context, db *sql.DB) (Snapshot, error) {
	if db == nil {
		return Snapshot{}, errors.New("missing graph database")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return Snapshot{}, err
	}
	defer tx.Rollback()
	var s Snapshot
	if err = tx.QueryRowContext(ctx, `SELECT version,transaction_timestamp() FROM corpus.publication_clock WHERE singleton`).Scan(&s.Version, &s.ObservedAt); err != nil {
		return Snapshot{}, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT origin_id,origin,observed_pages FROM corpus.siterank_nodes ORDER BY origin_id LIMIT $1`, SnapshotMaxOrigins+1)
	if err != nil {
		return Snapshot{}, err
	}
	defer rows.Close()
	for rows.Next() {
		if len(s.Origins) == SnapshotMaxOrigins {
			return Snapshot{}, ErrSnapshotCapacity
		}
		var n OriginNode
		if err = rows.Scan(&n.ID, &n.Origin, &n.ObservedPages); err != nil {
			return Snapshot{}, err
		}
		s.Origins = append(s.Origins, n)
	}
	if err = rows.Err(); err != nil {
		return Snapshot{}, err
	}
	if err = rows.Close(); err != nil {
		return Snapshot{}, err
	}
	rows, err = tx.QueryContext(ctx, `SELECT DISTINCT from_origin_id,to_origin_id FROM corpus.current_link_evidence ORDER BY from_origin_id,to_origin_id LIMIT $1`, SnapshotMaxEdges+1)
	if err != nil {
		return Snapshot{}, err
	}
	defer rows.Close()
	for rows.Next() {
		if len(s.Edges) == SnapshotMaxEdges {
			return Snapshot{}, ErrSnapshotCapacity
		}
		var e Edge
		if err = rows.Scan(&e.From, &e.To); err != nil {
			return Snapshot{}, err
		}
		s.Edges = append(s.Edges, e)
	}
	if err = rows.Err(); err != nil {
		return Snapshot{}, err
	}
	if err = rows.Close(); err != nil {
		return Snapshot{}, err
	}
	if err = tx.Commit(); err != nil {
		return Snapshot{}, err
	}
	return s, nil
}

// Evaluate collapses scheme aliases and PSL registrable groups. Private PSL
// suffixes remain tenant boundaries. Grouping is not proof of common ownership.
func Evaluate(ctx context.Context, s Snapshot) (Diagnostic, error) {
 return evaluateWith(ctx,s,Calculate)
}

func evaluateWith(ctx context.Context,s Snapshot,calculate func(context.Context,[]Site,[]Edge)(Report,error))(Diagnostic,error){
	if len(s.Origins) > SnapshotMaxOrigins || len(s.Edges) > SnapshotMaxEdges {
		return Diagnostic{}, ErrSnapshotCapacity
	}
	if s.Version < 0 || s.ObservedAt.IsZero() {
		return Diagnostic{}, errors.New("invalid graph snapshot metadata")
	}
	if err := ctx.Err(); err != nil {
		return Diagnostic{}, err
	}
	out := Diagnostic{Algorithm: DiagnosticAlgorithm, Version: s.Version, ObservedAt: s.ObservedAt, Scores: []OriginScore{}}
	nodes := append([]OriginNode(nil), s.Origins...)
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].ID < nodes[j].ID })
	byHost := map[string]int64{}
	byOrigin := map[int64]int64{}
	hosts := map[int64]string{}
	pages := map[int64]int64{}
	seenOrigins := map[string]bool{}
	for i, n := range nodes {
		if n.ID <= 0 || n.ObservedPages < 0 || i > 0 && nodes[i-1].ID == n.ID || seenOrigins[n.Origin] {
			return Diagnostic{}, errors.New("invalid origin node")
		}
		seenOrigins[n.Origin] = true
		normal, err := registry.Normalize(n.Origin)
		if err != nil || normal != n.Origin+"/" {
			return Diagnostic{}, errors.New("noncanonical origin node")
		}
		u, err := url.Parse(normal)
		if err != nil {
			return Diagnostic{}, err
		}
		host := u.Hostname()
		if !dnsHost(host) {
			byOrigin[n.ID] = 0
			out.ExcludedOrigins++
			continue
		}
		group, err := publicsuffix.EffectiveTLDPlusOne(host)
		if err != nil { group = host }
		id, ok := byHost[group]
		if !ok {
			id = n.ID
			byHost[group] = id
		}
		byOrigin[n.ID] = id
		hosts[n.ID] = host
		// Use max, not sum: aliases and subdomains may duplicate observations.
		if n.ObservedPages > pages[id] {
			pages[id] = n.ObservedPages
		}
	}
	graph := make([]Site, 0, len(byHost))
	for _, id := range byHost {
		count := pages[id]
		if count > 1000000 {
			count = 1000000
		}
		graph = append(graph, Site{ID: id, ObservedPages: int(count)})
	}
	edges := make([]Edge, 0, len(s.Edges))
	for _, e := range s.Edges {
		from, ok := byOrigin[e.From]
		to, yes := byOrigin[e.To]
		if !ok || !yes {
			return Diagnostic{}, errors.New("edge outside snapshot")
		}
		if from != 0 && to != 0 && from != to {
			edges = append(edges, Edge{From: from, To: to})
		}
	}
	var err error
	out.EvidenceSHA256, err = evidenceDigest(nodes, s.Edges)
	if err != nil {
		return Diagnostic{}, err
	}
	edges, out.ReciprocalEdges, err = independentEdges(ctx, edges)
	if err != nil {
		return Diagnostic{}, err
	}
	out.RawHostEdges = len(edges) + out.ReciprocalEdges
	out.Groups = len(graph)
	exactHosts := map[string]bool{}
	for _,host := range hosts { exactHosts[host]=true }
	out.Hosts = len(exactHosts)
	if len(graph) == 0 {
		return out, nil
	}
	r, err := calculate(ctx, graph, edges)
	if err != nil {
		return Diagnostic{}, err
	}
	if !r.Converged {
		return Diagnostic{}, errors.New("graph did not converge")
	}
	out.Edges, out.Iterations, out.Residual = r.UniqueEdges, r.Iterations, r.Residual
	scores := map[int64]Score{}
	for _, score := range r.Scores {
		scores[score.SiteID] = score
	}
	for _, n := range nodes {
		if byOrigin[n.ID] == 0 {
			continue
		}
		score := scores[byOrigin[n.ID]]
		out.Scores = append(out.Scores, OriginScore{OriginID: n.ID, Host: hosts[n.ID], Authority: score.EffectiveAuthority, Confidence: score.Confidence, Inlinks: score.Inlinks})
	}
	return out, nil
}
