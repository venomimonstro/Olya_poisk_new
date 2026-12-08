package webmaster

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"

	"github.com/venomimonstro/Olya_poisk_new/internal/identity"
)

func TestSubmissionURL(t *testing.T) {
	for _, tc := range []struct {
		path, kind string
		valid      bool
	}{
		{"/", "page", true}, {"/catalog/item-2.html", "page", true}, {"/sitemap.XML", "sitemap", true}, {"/nested/sitemap.xml", "sitemap", true},
		{"/sitemap.xml", "page", false}, {"/sitemap.xml.gz", "sitemap", true}, {"/sitemap.xml.gz", "page", false}, {"/archive.gz", "sitemap", false}, {"/page", "sitemap", false}, {"/a?q=1", "page", false}, {"/a?", "page", false}, {"/a#x", "page", false}, {"/a/%2e%2e/b", "page", false}, {"/a/../b", "page", false}, {"/a//b", "page", false}, {"/.git/config", "page", false}, {"/admin/sitemap.xml", "sitemap", false}, {"/wp-login.php", "page", false}, {"/robots.txt", "page", false}, {"/doc.pdf/", "page", false}, {"/a/b/c/d/e/f/g", "page", false}, {"/" + strings.Repeat("a", 512), "page", false}, {"/страница", "page", false}, {"/a", "other", false},
	} {
		t.Run(tc.path+"/"+tc.kind, func(t *testing.T) {
			got, e := submissionURL("https://EXAMPLE.org:443"+tc.path, tc.kind)
			if tc.valid {
				if e != nil || got != "https://example.org"+tc.path {
					t.Fatal(got, e)
				}
			} else if !errors.Is(e, ErrProof) || got != "" {
				t.Fatal(got, e)
			}
		})
	}
}
func TestSubmitURLAdapter(t *testing.T) {
	session, digest, e := identity.NewSession()
	if e != nil {
		t.Fatal(e)
	}
	status, kind, raw := "queued", "page", "https://example.org/a"
	calls := 0
	var failure error
	db := sql.OpenDB(reportConnector{func(q string, args []driver.NamedValue) (driver.Rows, error) {
		calls++
		if q != `SELECT workspace.submit_url($1,$2::uuid,$3::uuid,$4,$5)` || len(args) != 5 || string(args[0].Value.([]byte)) != string(digest[:]) || args[1].Value != reportProject || args[2].Value != reportProperty || args[3].Value != raw || args[4].Value != kind {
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
	if _, e = s.SubmitURL(ctx, "bad", reportProject, reportProperty, raw, kind); !errors.Is(e, ErrProof) {
		t.Fatal(e)
	}
	if _, e = s.SubmitURL(ctx, session, reportProject, "bad", raw, kind); !errors.Is(e, ErrProof) {
		t.Fatal(e)
	}
	if _, e = s.SubmitURL(ctx, session, reportProject, reportProperty, "https://example.org/admin", kind); !errors.Is(e, ErrProof) || calls != 0 {
		t.Fatal(e, calls)
	}
	for _, v := range []string{"queued", "already_known", "not_eligible", "quota", "capacity", "invalid"} {
		t.Run(v, func(t *testing.T) {
			status = v
			got, e := s.SubmitURL(ctx, session, reportProject, reportProperty, raw, kind)
			if v == "invalid" {
				if !errors.Is(e, ErrProof) || got != "" {
					t.Fatal(got, e)
				}
			} else if got != v || e != nil {
				t.Fatal(got, e)
			}
		})
	}
	raw, kind, status = "https://example.org/sitemap.xml.gz", "sitemap", "queued"
	if got, e := s.SubmitURL(ctx, session, reportProject, reportProperty, raw, kind); got != "queued" || e != nil {
		t.Fatal(got, e)
	}
	failure = errors.New("access denied")
	if got, e := s.SubmitURL(ctx, session, reportProject, reportProperty, raw, kind); got != "" || !errors.Is(e, failure) || calls != 8 {
		t.Fatal(got, e, calls)
	}
}
