package webmaster

import (
	"context"

	"github.com/venomimonstro/Olya_poisk_new/internal/identity"
)

// ResetVerification suspends project-specific ownership rights without
// deleting the property or changing public indexing. A fresh proof is needed
// to regain access; the database rechecks the owner and consumes old tokens.
func (s Store) ResetVerification(ctx context.Context, session, project, property string) error {
	digest, err := identity.SessionDigest(session)
	if err != nil || s.DB == nil || !uuidPattern.MatchString(project) || !uuidPattern.MatchString(property) {
		return ErrProof
	}
	_, err = s.DB.ExecContext(ctx, `SELECT workspace.reset_property_verification($1,$2::uuid,$3::uuid)`, digest[:], project, property)
	return err
}
