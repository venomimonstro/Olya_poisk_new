package webmaster

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/venomimonstro/Olya_poisk_new/internal/identity"
	"github.com/venomimonstro/Olya_poisk_new/internal/registry"
)

const MaxSitemapRows = 16

type SitemapRow struct {
	URL, Queue             string
	Depth, Attempts        int
	Entries                *int
	Partial                *bool
	CheckedAt, SubmittedAt *time.Time
	DueAt                  time.Time
}

func (r SitemapRow) QueueLabel() string { return (Inspection{Queue: r.Queue}).QueueLabel() }
func (r SitemapRow) ResultLabel() string {
	if r.CheckedAt == nil {
		return "Нет сохранённого успешного разбора"
	}
	if r.Partial != nil && *r.Partial {
		return "Частичная обработка"
	}
	return "Разбор завершён"
}

// Sitemaps reads retained map jobs, not published-page counts. Last successful
// parse metadata can coexist with a later failed or paused queue state.
func (s Store) Sitemaps(ctx context.Context, session, project, property string) ([]SitemapRow, error) {
	digest, err := identity.SessionDigest(session)
	if err != nil || s.DB == nil || !uuidPattern.MatchString(project) || !uuidPattern.MatchString(property) {
		return nil, ErrProof
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT url,queue_state,depth,attempts,entries,partial,checked_at,due_at,submitted_at FROM workspace.list_sitemaps($1,$2::uuid,$3::uuid)`, digest[:], project, property)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SitemapRow, 0, MaxSitemapRows)
	seen := map[string]bool{}
	origin := ""
	for rows.Next() {
		var r SitemapRow
		if err = rows.Scan(&r.URL, &r.Queue, &r.Depth, &r.Attempts, &r.Entries, &r.Partial, &r.CheckedAt, &r.DueAt, &r.SubmittedAt); err != nil {
			return nil, err
		}
		if len(out) >= MaxSitemapRows || seen[r.URL] || r.Depth < 1 || r.Depth > 3 || r.Attempts < 0 || r.Attempts > 5 || r.DueAt.IsZero() {
			return nil, ErrProof
		}
		switch r.Queue {
		case "queued", "leased", "done", "failed", "paused":
		default:
			return nil, ErrProof
		}
		if (r.Entries == nil) != (r.CheckedAt == nil) || (r.Partial == nil) != (r.CheckedAt == nil) || r.Entries != nil && (*r.Entries < 0 || *r.Entries > 50000) || r.CheckedAt != nil && r.CheckedAt.IsZero() || r.SubmittedAt != nil && r.SubmittedAt.IsZero() {
			return nil, ErrProof
		}
		n, e := registry.Normalize(r.URL)
		if e != nil || n != r.URL {
			return nil, ErrProof
		}
		u, e := url.Parse(n)
		if e != nil || u.RawQuery != "" || u.ForceQuery || len(u.EscapedPath()) > 512 || strings.Count(u.Path, "/") > 6 || !strings.HasSuffix(strings.ToLower(u.Path), ".xml") {
			return nil, ErrProof
		}
		scope, e := ParseScope(u.Scheme + "://" + u.Host)
		if e != nil || origin != "" && scope.Origin != origin {
			return nil, ErrProof
		}
		origin = scope.Origin
		seen[r.URL] = true
		out = append(out, r)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
