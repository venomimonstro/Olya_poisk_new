package webmaster

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/venomimonstro/Olya_poisk_new/internal/identity"
)

type recrawlRow struct {
	status string
	sent   bool
}

func (*recrawlRow) Columns() []string { return []string{"status"} }
func (*recrawlRow) Close() error      { return nil }
func (r *recrawlRow) Next(dst []driver.Value) error {
	if r.sent {
		return io.EOF
	}
	r.sent = true
	dst[0] = r.status
	return nil
}

func TestRequestRecrawlAdapter(t *testing.T) {
	session, digest, err := identity.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	status := "scheduled"
	var failure error
	db := sql.OpenDB(reportConnector{func(q string, args []driver.NamedValue) (driver.Rows, error) {
		calls++
		if q != `SELECT workspace.request_recrawl($1,$2::uuid,$3::uuid,$4)` || len(args) != 4 || string(args[0].Value.([]byte)) != string(digest[:]) || args[1].Value != reportProject || args[2].Value != reportProperty || args[3].Value != "https://example.org/a?b=1&a=2" {
			t.Fatal("incorrect request scope", q)
		}
		if failure != nil {
			return nil, failure
		}
		return &recrawlRow{status: status}, nil
	}})
	defer db.Close()
	s := Store{DB: db}
	ctx := context.Background()
	for _, raw := range []string{"http://example.org/a", "https://127.0.0.1/a", "https://user@example.org/a", "https://example.org/a#x", "/relative", "https://example.org/" + strings.Repeat("a", 1024)} {
		if _, e := s.RequestRecrawl(ctx, session, reportProject, reportProperty, raw); !errors.Is(e, ErrProof) {
			t.Fatal(raw, e)
		}
	}
	for _, tc := range [][3]string{{"bad", reportProject, reportProperty}, {session, "bad", reportProperty}, {session, reportProject, "bad"}} {
		if _, e := s.RequestRecrawl(ctx, tc[0], tc[1], tc[2], "https://example.org/a"); !errors.Is(e, ErrProof) {
			t.Fatal(e)
		}
	}
	if calls != 0 {
		t.Fatal(calls)
	}
	run := func() (string, error) {
		return s.RequestRecrawl(ctx, session, reportProject, reportProperty, "https://EXAMPLE.org:443/a?b=1&a=2")
	}
	for _, v := range []string{"scheduled", "already_due", "not_eligible", "cooldown", "quota", "invented"} {
		t.Run(v, func(t *testing.T) {
			status = v
			got, e := run()
			if v == "invented" {
				if got != "" || !errors.Is(e, ErrProof) {
					t.Fatal(got, e)
				}
			} else if got != v || e != nil {
				t.Fatal(got, e)
			}
		})
	}
	failure = errors.New("access denied")
	if got, e := run(); got != "" || !errors.Is(e, failure) || calls != 7 {
		t.Fatal(got, e, calls)
	}
}
