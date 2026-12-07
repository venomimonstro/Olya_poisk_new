package webmaster

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"

	"github.com/venomimonstro/Olya_poisk_new/internal/identity"
)

func TestResetVerificationAdapter(t *testing.T) {
	session, digest, err := identity.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	denied := errors.New("database denied scope")
	var failure error
	db := sql.OpenDB(reportConnector{func(q string, args []driver.NamedValue) (driver.Rows, error) {
		calls++
		if q != `SELECT workspace.reset_property_verification($1,$2::uuid,$3::uuid)` || len(args) != 3 || string(args[0].Value.([]byte)) != string(digest[:]) || args[1].Value != reportProject || args[2].Value != reportProperty {
			t.Fatal("incorrect reset scope", q)
		}
		return nil, failure
	}})
	defer db.Close()
	s := Store{DB: db}
	ctx := context.Background()
	for _, tc := range [][3]string{{"bad", reportProject, reportProperty}, {session, "bad", reportProperty}, {session, reportProject, "bad"}} {
		if err := s.ResetVerification(ctx, tc[0], tc[1], tc[2]); !errors.Is(err, ErrProof) {
			t.Fatal(err)
		}
	}
	if err := (Store{}).ResetVerification(ctx, session, reportProject, reportProperty); !errors.Is(err, ErrProof) || calls != 0 {
		t.Fatal(err, calls)
	}
	if err := s.ResetVerification(ctx, session, reportProject, reportProperty); err != nil || calls != 1 {
		t.Fatal(err, calls)
	}
	failure = denied
	if err := s.ResetVerification(ctx, session, reportProject, reportProperty); !errors.Is(err, denied) || calls != 2 {
		t.Fatal(err, calls)
	}
}
