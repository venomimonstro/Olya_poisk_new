package webmaster

import (
	"context"

	"github.com/venomimonstro/Olya_poisk_new/internal/identity"
)

// RequestRecrawl asks the normal scheduler to advance a completed HTML job.
// A successful request is not an immediate fetch or publication guarantee.
func (s Store) RequestRecrawl(ctx context.Context, session, project, property, raw string) (string, error) {
	digest, err := identity.SessionDigest(session)
	if err != nil || s.DB == nil || !uuidPattern.MatchString(project) || !uuidPattern.MatchString(property) {
		return "", ErrProof
	}
	normalized, err := normalizePageURL(raw)
	if err != nil {
		return "", err
	}
	var status string
	err = s.DB.QueryRowContext(ctx, `SELECT workspace.request_recrawl($1,$2::uuid,$3::uuid,$4)`, digest[:], project, property, normalized).Scan(&status)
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
