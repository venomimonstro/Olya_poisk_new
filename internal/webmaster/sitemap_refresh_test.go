package webmaster

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"

	"github.com/venomimonstro/Olya_poisk_new/internal/identity"
)

func TestSitemapRefreshAdapter(t *testing.T) {
	session, digest, err := identity.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	status := "scheduled"
	calls := 0
	var failure error
	db := sql.OpenDB(reportConnector{func(q string, args []driver.NamedValue) (driver.Rows, error) {
		calls++
		if q != `SELECT workspace.request_sitemap_refresh($1,$2::uuid,$3::uuid,$4)` || len(args) != 4 || string(args[0].Value.([]byte)) != string(digest[:]) || args[1].Value != reportProject || args[2].Value != reportProperty || args[3].Value != "https://example.org/nested/Sitemap.XML.GZ" {
			t.Fatal(q, args)
		}
		if failure != nil {
			return nil, failure
		}
		return &recrawlRow{status: status}, nil
	}})
	defer db.Close()
	s := Store{DB: db}
	ctx := context.Background()
	for _, raw := range []string{"http://example.org/a.xml", "https://example.org/a.xml?q=1", "https://example.org/a.xml?", "https://example.org/a.xml#x", "https://example.org/a.tar.gz", "https://example.org/a.html", "https://example.org/a/b/c/d/e/f/g.xml"} {
		if _, e := s.RequestSitemapRefresh(ctx, session, reportProject, reportProperty, raw); !errors.Is(e, ErrProof) {
			t.Fatal(raw, e)
		}
	}
	if _, e := s.RequestSitemapRefresh(ctx, "bad", reportProject, reportProperty, "https://example.org/a.xml"); !errors.Is(e, ErrProof) || calls != 0 {
		t.Fatal(e, calls)
	}
	run := func() (string, error) {
		return s.RequestSitemapRefresh(ctx, session, reportProject, reportProperty, "https://EXAMPLE.org:443/nested/Sitemap.XML.GZ")
	}
	for _, v := range []string{"scheduled", "already_due", "not_eligible", "cooldown", "quota", "invalid"} {
		t.Run(v, func(t *testing.T) {
			status = v
			got, e := run()
			if v == "invalid" {
				if got != "" || !errors.Is(e, ErrProof) {
					t.Fatal(got, e)
				}
			} else if got != v || e != nil {
				t.Fatal(got, e)
			}
		})
	}
	failure = errors.New("database denied")
	if got, e := run(); got != "" || !errors.Is(e, failure) || calls != 7 {
		t.Fatal(got, e, calls)
	}
}
