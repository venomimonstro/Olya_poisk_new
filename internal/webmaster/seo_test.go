package webmaster

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/venomimonstro/Olya_poisk_new/internal/identity"
)

type auditRow struct{ values []driver.Value }

func (*auditRow) Columns() []string {
	return []string{"title", "description", "heading_chars", "body_bytes", "cms", "cms_confidence", "schema_types", "revision_at", "published", "heading_profile","profile_version","page_kind","script_group","quality_flags","token_count"}
}
func (*auditRow) Close() error { return nil }
func (r *auditRow) Next(dst []driver.Value) error {
	if r.values == nil {
		return io.EOF
	}
	copy(dst, r.values)
	r.values = nil
	return nil
}

func TestAuditURL(t *testing.T) {
	session, digest, e := identity.NewSession()
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	base := []driver.Value{"Ремонт квартир", "", int64(0), int64(1024), "wordpress", int64(2), int64(8), now, false, "",int64(0),"unknown","unknown",int64(0),int64(0)}
	values := base
	calls := 0
	var failure error
	db := sql.OpenDB(reportConnector{func(q string, args []driver.NamedValue) (driver.Rows, error) {
		calls++
		if q != `SELECT title,description,heading_chars,body_bytes,cms,cms_confidence,schema_types,revision_at,published,heading_profile,profile_version,page_kind,script_group,quality_flags,token_count FROM workspace.audit_url_v3($1,$2::uuid,$3::uuid,$4)` || len(args) != 4 || string(args[0].Value.([]byte)) != string(digest[:]) || args[1].Value != reportProject || args[2].Value != reportProperty || args[3].Value != "https://example.org/a?b=1&a=2" {
			t.Fatal(q, args)
		}
		if failure != nil {
			return nil, failure
		}
		return &auditRow{values: values}, nil
	}})
	defer db.Close()
	s := Store{DB: db}
	ctx := context.Background()
	for _, raw := range []string{"http://example.org/a", "https://example.org/a#x", "https://user@example.org/a", "/relative"} {
		if _, e = s.AuditURL(ctx, session, reportProject, reportProperty, raw); !errors.Is(e, ErrProof) {
			t.Fatal(raw, e)
		}
	}
	if _, e = s.AuditURL(ctx, "bad", reportProject, reportProperty, "https://example.org/a"); !errors.Is(e, ErrProof) || calls != 0 {
		t.Fatal(e, calls)
	}
	run := func() (SEOAudit, error) {
		return s.AuditURL(ctx, session, reportProject, reportProperty, "https://EXAMPLE.org:443/a?b=1&a=2")
	}
	a, e := run()
	if e != nil || !a.Available || a.Published || a.TitleChars() != 14 || len(a.Suggestions()) != 3 || a.BodyBytes != 1024 {
		t.Fatal(a, e, a.Suggestions())
	}
	values = nil
	a, e = run()
	if e != nil || a.Available || a.URL == "" || len(a.Suggestions()) != 0 {
		t.Fatal(a, e)
	}
	for _, tc := range []struct {
		name   string
		column int
		value  driver.Value
	}{{"title", 0, strings.Repeat("a", 8193)}, {"utf8", 1, "\xff"}, {"heading", 2, int64(-1)}, {"body", 3, int64(0)}, {"cms", 4, "unknown"}, {"confidence", 5, int64(0)}, {"schema", 6, int64(32)}, {"time", 7, time.Time{}}, {"heading profile", 9, "invalid"}} {
		t.Run(tc.name, func(t *testing.T) {
			values = append([]driver.Value(nil), base...)
			values[tc.column] = tc.value
			if a, e := run(); !errors.Is(e, ErrProof) || a.Available || a.URL != "" {
				t.Fatal(a, e)
			}
		})
	}
	failure = errors.New("database denied")
	if a, e := run(); !errors.Is(e, failure) || a.URL != "" {
		t.Fatal(a, e)
	}
}
func TestSEOEditorialHeuristics(t *testing.T) {
	a := SEOAudit{Available: true, Title: strings.Repeat("я", 40), Description: strings.Repeat("я", 120), HeadingChars: 20}
	if len(a.Suggestions()) != 0 {
		t.Fatal(a.Suggestions())
	}
	a.Title = strings.Repeat("я", 66)
	a.Description = strings.Repeat("я", 171)
	if len(a.Suggestions()) != 2 {
		t.Fatal(a.Suggestions())
	}
}
