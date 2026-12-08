package webmaster

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/venomimonstro/Olya_poisk_new/internal/identity"
)

type mapRows struct {
	data [][]driver.Value
	fail bool
}

func (*mapRows) Columns() []string {
	return []string{"url", "queue_state", "depth", "attempts", "entries", "partial", "checked_at", "due_at", "submitted_at"}
}
func (*mapRows) Close() error { return nil }
func (r *mapRows) Next(dst []driver.Value) error {
	if len(r.data) == 0 {
		if r.fail {
			return errors.New("read failed")
		}
		return io.EOF
	}
	copy(dst, r.data[0])
	r.data = r.data[1:]
	return nil
}

func TestSitemapReport(t *testing.T) {
	session, digest, e := identity.NewSession()
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	calls := 0
	var data [][]driver.Value
	fail := false
	db := sql.OpenDB(reportConnector{func(q string, args []driver.NamedValue) (driver.Rows, error) {
		calls++
		if q != `SELECT url,queue_state,depth,attempts,entries,partial,checked_at,due_at,submitted_at FROM workspace.list_sitemaps($1,$2::uuid,$3::uuid)` || len(args) != 3 || string(args[0].Value.([]byte)) != string(digest[:]) || args[1].Value != reportProject || args[2].Value != reportProperty {
			t.Fatal(q, args)
		}
		return &mapRows{data: data, fail: fail}, nil
	}})
	defer db.Close()
	s := Store{DB: db}
	ctx := context.Background()
	if _, e = s.Sitemaps(ctx, "bad", reportProject, reportProperty); !errors.Is(e, ErrProof) || calls != 0 {
		t.Fatal(e, calls)
	}
	run := func() ([]SitemapRow, error) { return s.Sitemaps(ctx, session, reportProject, reportProperty) }
	got, e := run()
	if e != nil || got == nil || len(got) != 0 {
		t.Fatal(got, e)
	}
	data = [][]driver.Value{{"https://example.org/a.xml.gz", "failed", int64(1), int64(5), int64(12), true, now, now, now}, {"https://example.org/b.xml", "queued", int64(2), int64(0), nil, nil, nil, now, nil}}
	got, e = run()
	if e != nil || len(got) != 2 || got[0].ResultLabel() != "Частичная обработка" || *got[0].Entries != 12 || got[1].ResultLabel() != "Нет сохранённого успешного разбора" {
		t.Fatal(got, e)
	}
	base := append([]driver.Value(nil), data[0]...)
	for _, tc := range []struct {
		name   string
		column int
		value  driver.Value
	}{{"depth", 2, int64(4)}, {"attempts", 3, int64(6)}, {"queue", 1, "bad"}, {"entries", 4, int64(50001)}, {"partial", 5, nil}, {"time", 6, nil}, {"query", 0, "https://example.org/a.xml?q=1"}, {"nonmap", 0, "https://example.org/a.html"}} {
		t.Run(tc.name, func(t *testing.T) {
			row := append([]driver.Value(nil), base...)
			row[tc.column] = tc.value
			data = [][]driver.Value{row}
			if got, e := run(); got != nil || !errors.Is(e, ErrProof) {
				t.Fatal(got, e)
			}
		})
	}
	data = [][]driver.Value{base, base}
	if got, e := run(); got != nil || !errors.Is(e, ErrProof) {
		t.Fatal(got, e)
	}
	foreign := append([]driver.Value(nil), base...)
	foreign[0] = "https://foreign.example/b.xml"
	data = [][]driver.Value{base, foreign}
	if got, e := run(); got != nil || !errors.Is(e, ErrProof) {
		t.Fatal(got, e)
	}
	data = nil
	for i := 0; i <= MaxSitemapRows; i++ {
		row := append([]driver.Value(nil), base...)
		row[0] = fmt.Sprintf("https://example.org/%d.xml", i)
		data = append(data, row)
	}
	if got, e := run(); got != nil || !errors.Is(e, ErrProof) {
		t.Fatal(got, e)
	}
	data = [][]driver.Value{base}
	fail = true
	if got, e := run(); got != nil || e == nil {
		t.Fatal(got, e)
	}
}
