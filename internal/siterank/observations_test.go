package siterank

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestSelectOrigins(t *testing.T) {
	links := []string{"https://Example.org/a?private=1", "http://example.org/b", "https://other.example/path?token=secret", "https://other.example/second", "http://other.example/", "https://user:pass@bad.example/", "http://127.0.0.1/", "https://a.internal/", "https://localhost/", "javascript:alert(1)", "https://third.example:443/a#x"}
	got, err := SelectOrigins("https://example.org/", links)
	want := []string{"http://other.example", "https://other.example", "https://third.example"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatal(got, err)
	}
	for _, source := range []string{"https://example.org/#x", "not a URL"} {
		if _, err := SelectOrigins(source, links); err == nil {
			t.Fatal(source)
		}
	}
	if _, err := SelectOrigins("https://example.org/", make([]string, MaxObservedLinks+1)); err == nil {
		t.Fatal("oversized input")
	}
	if got, err := SelectOrigins("http://127.0.0.1/", links); err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
}

func TestOriginSampleDeterministic(t *testing.T) {
	links := make([]string, MaxObservedLinks)
	for i := range links {
		links[i] = fmt.Sprintf("https://site%d.example/page", i)
	}
	a, err := SelectOrigins("https://example.org/a", links)
	if err != nil || len(a) != MaxTargetOrigins {
		t.Fatal(a, err)
	}
	for i, j := 0, len(links)-1; i < j; i, j = i+1, j-1 {
		links[i], links[j] = links[j], links[i]
	}
	b, err := SelectOrigins("https://example.org/b", links)
	if err != nil || !reflect.DeepEqual(a, b) {
		t.Fatal(a, b, err)
	}
}

type observationDB struct {
	t                  *testing.T
	values             []string
	fail               bool
	commits, rollbacks int
}
type observationConn struct{ *observationDB }
type observationDriver struct{}

func (observationDriver) Open(string) (driver.Conn, error)            { return nil, errors.New("connector only") }
func (d *observationDB) Driver() driver.Driver                        { return observationDriver{} }
func (d *observationDB) Connect(context.Context) (driver.Conn, error) { return observationConn{d}, nil }
func (c observationConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected prepare")
}
func (c observationConn) Close() error              { return nil }
func (c observationConn) Begin() (driver.Tx, error) { return c, nil }
func (c observationConn) Commit() error             { c.commits++; return nil }
func (c observationConn) Rollback() error           { c.rollbacks++; return nil }
func (c observationConn) ExecContext(_ context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	if !strings.Contains(q, "ON CONFLICT(document_id) DO UPDATE") || !strings.Contains(q, "target_origins=excluded.target_origins") || len(args) != 3 || args[0].Value != int64(1) || args[1].Value != int64(2) {
		c.t.Fatal(q, args)
	}
	c.values = append(c.values, args[2].Value.(string))
	if c.fail {
		return nil, errors.New("write failed")
	}
	return driver.RowsAffected(1), nil
}
func TestWriteObservationReplacesAndUsesCallerTransaction(t *testing.T) {
	d := &observationDB{t: t}
	db := sql.OpenDB(d)
	defer db.Close()
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err = WriteObservation(ctx, tx, 1, 2, "https://example.org/", []string{"https://other.example/page?private=1"}); err != nil {
		t.Fatal(err)
	}
	if err = WriteObservation(ctx, tx, 1, 2, "https://example.org/", nil); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(d.values, []string{`["https://other.example"]`, `[]`}) || d.commits != 0 {
		t.Fatal(d)
	}
	d.fail = true
	if err = WriteObservation(ctx, tx, 1, 2, "https://example.org/", nil); err == nil {
		t.Fatal("write error swallowed")
	}
	if err = tx.Rollback(); err != nil || d.rollbacks != 1 || d.commits != 0 {
		t.Fatal(err, d)
	}
}
