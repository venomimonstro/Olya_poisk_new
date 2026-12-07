package webmaster

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/venomimonstro/Olya_poisk_new/internal/identity"
)

type inspectionRows struct{ values []driver.Value }

func (r *inspectionRows) Columns() []string {
	return []string{"status", "queue_state", "attempts", "last_checked", "due_at"}
}
func (r *inspectionRows) Close() error { return nil }
func (r *inspectionRows) Next(dst []driver.Value) error {
	if r.values == nil {
		return io.EOF
	}
	copy(dst, r.values)
	r.values = nil
	return nil
}

func TestInspectURLAdapter(t *testing.T) {
	session, digest, e := identity.NewSession()
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	calls := 0
	status, queue := "published", "done"
	attempts := int64(0)
	var due any = now
	var failure error
	db := sql.OpenDB(reportConnector{func(q string, args []driver.NamedValue) (driver.Rows, error) {
		calls++
		if q != `SELECT status,queue_state,attempts,last_checked,due_at FROM workspace.inspect_url($1,$2::uuid,$3::uuid,$4)` || len(args) != 4 || string(args[0].Value.([]byte)) != string(digest[:]) || args[1].Value != reportProject || args[2].Value != reportProperty || args[3].Value != "https://example.org/a?b=1&a=2" {
			t.Fatal(q, args)
		}
		if failure != nil {
			return nil, failure
		}
		return &inspectionRows{[]driver.Value{status, queue, attempts, now, due}}, nil
	}})
	defer db.Close()
	s := Store{DB: db}
	ctx := context.Background()
	for _, raw := range []string{"http://example.org/a", "https://127.0.0.1/a", "https://user@example.org/a", "https://example.org/a#x", "https://example.org/a b", "/relative"} {
		if _, e = s.InspectURL(ctx, session, reportProject, reportProperty, raw); !errors.Is(e, ErrProof) {
			t.Fatal(raw, e)
		}
	}
	if _, e = s.InspectURL(ctx, "bad", reportProject, reportProperty, "https://example.org/a"); !errors.Is(e, ErrProof) || calls != 0 {
		t.Fatal(e, calls)
	}
	run := func() (Inspection, error) {
		return s.InspectURL(ctx, session, reportProject, reportProperty, "https://EXAMPLE.org:443/a?b=1&a=2")
	}
	got, e := run()
	if e != nil || got.Status != "published" || got.Queue != "done" || got.URL != "https://example.org/a?b=1&a=2" || got.LastChecked == nil || !got.LastChecked.Equal(now) {
		t.Fatal(got, e)
	}
	for _, tc := range []struct {
		status, queue string
		attempts      int64
		due           any
		valid         bool
	}{
		{"unknown", "unknown", 0, nil, true}, {"hidden", "paused", 3, now, true}, {"origin_blocked", "queued", 0, now, true}, {"invented", "done", 0, now, false}, {"published", "invented", 0, now, false}, {"published", "unknown", 1, nil, false}, {"published", "done", 6, now, false}, {"published", "queued", 0, nil, false},
	} {
		t.Run(tc.status+"/"+tc.queue, func(t *testing.T) {
			status, queue, attempts, due = tc.status, tc.queue, tc.attempts, tc.due
			v, e := run()
			if tc.valid {
				if e != nil || v.Status != status {
					t.Fatal(v, e)
				}
			} else if !errors.Is(e, ErrProof) {
				t.Fatal(v, e)
			}
		})
	}
	failure = errors.New("access denied")
	if got, e = run(); !errors.Is(e, failure) || got.URL != "" {
		t.Fatal(got, e)
	}
}
