package webmaster

import (
	"context"
	"net/url"
	"strings"

	"github.com/venomimonstro/Olya_poisk_new/internal/identity"
)

// RequestSitemapRefresh advances only existing completed XML jobs. It shares
// the page recrawl budget and does not reset failed jobs or fetch a URL itself.
func (s Store) RequestSitemapRefresh(ctx context.Context, session, project, property, raw string) (string, error) {
	digest, err := identity.SessionDigest(session)
	if err != nil || s.DB == nil || !uuidPattern.MatchString(project) || !uuidPattern.MatchString(property) {
		return "", ErrProof
	}
	normalized, err := normalizePageURL(raw)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(normalized)
	if err != nil || u.RawQuery != "" || u.ForceQuery || len(u.EscapedPath()) > 512 || strings.Count(u.Path, "/") > 6 || !strings.HasSuffix(strings.ToLower(u.Path), ".xml") {
		return "", ErrProof
	}
	var status string
	err = s.DB.QueryRowContext(ctx, `SELECT workspace.request_sitemap_refresh($1,$2::uuid,$3::uuid,$4)`, digest[:], project, property, normalized).Scan(&status)
	if err != nil {
		return "", err
	}
	switch status {
	case "scheduled", "already_due", "not_eligible", "cooldown", "quota":
		return status, nil
	default:
		return "", ErrProof
	}
}
