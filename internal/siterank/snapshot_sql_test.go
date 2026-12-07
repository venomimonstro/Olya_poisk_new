package siterank

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

type snapshotDB struct {
	t                           *testing.T
	mode                        string
	queries, commits, rollbacks int
	now                         time.Time
}
type snapshotConn struct{ *snapshotDB }

func (d *snapshotDB) Driver() driver.Driver                        { return observationDriver{} }
func (d *snapshotDB) Connect(context.Context) (driver.Conn, error) { return snapshotConn{d}, nil }
func (c snapshotConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected prepare")
}
func (c snapshotConn) Close() error { return nil }
func (c snapshotConn) Begin() (driver.Tx, error) {
	return nil, errors.New("explicit transaction required")
}
func (c snapshotConn) BeginTx(_ context.Context, o driver.TxOptions) (driver.Tx, error) {
	if !o.ReadOnly || o.Isolation != driver.IsolationLevel(sql.LevelRepeatableRead) {
		c.t.Fatal(o)
	}
	return c, nil
}
func (c snapshotConn) Commit() error   { c.commits++; return nil }
func (c snapshotConn) Rollback() error { c.rollbacks++; return nil }

type snapshotRows struct {
	cols  []string
	rows  [][]driver.Value
	count int
	fail  bool
}

func (r *snapshotRows) Columns() []string { return r.cols }
func (r *snapshotRows) Close() error      { return nil }
func (r *snapshotRows) Next(out []driver.Value) error {
	if r.count == 0 {
		if r.fail {
			return errors.New("stream failed")
		}
		return io.EOF
	}
	r.count--
	copy(out, r.rows[0])
	if len(r.rows) > 1 {
		r.rows = r.rows[1:]
	}
	return nil
}
func (c snapshotConn) QueryContext(_ context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	c.queries++
	switch c.queries {
	case 1:
		if !strings.Contains(q, "publication_clock") || !strings.Contains(q, "transaction_timestamp()") || len(args) != 0 {
			c.t.Fatal(q, args)
		}
		return &snapshotRows{cols: []string{"version", "observed_at"}, rows: [][]driver.Value{{int64(7), c.now}}, count: 1}, nil
	case 2:
		if !strings.Contains(q, "corpus.siterank_nodes") || !strings.Contains(q, "LIMIT $1") || len(args) != 1 || args[0].Value != int64(SnapshotMaxOrigins+1) {
			c.t.Fatal(q, args)
		}
		n := 2
		if c.mode == "origin cap" {
			n = SnapshotMaxOrigins + 1
		}
		return &snapshotRows{cols: []string{"origin_id", "origin", "observed_pages"}, rows: [][]driver.Value{{int64(1), "https://a.example", int64(5)}, {int64(2), "https://b.example", int64(5)}}, count: n, fail: c.mode == "node stream"}, nil
	case 3:
		if !strings.Contains(q, "SELECT DISTINCT from_origin_id,to_origin_id") || !strings.Contains(q, "current_link_evidence") || len(args) != 1 || args[0].Value != int64(SnapshotMaxEdges+1) {
			c.t.Fatal(q, args)
		}
		n := 1
		if c.mode == "edge cap" {
			n = SnapshotMaxEdges + 1
		}
		return &snapshotRows{cols: []string{"from", "to"}, rows: [][]driver.Value{{int64(1), int64(2)}}, count: n, fail: c.mode == "edge stream"}, nil
	default:
		c.t.Fatal("unexpected query", q)
		return nil, errors.New("unexpected query")
	}
}
func TestLoadSnapshotTransaction(t *testing.T) {
	for _, tc := range []struct {
		mode     string
		queries  int
		capacity bool
	}{{"success", 3, false}, {"origin cap", 2, true}, {"node stream", 2, false}, {"edge cap", 3, true}, {"edge stream", 3, false}} {
		t.Run(tc.mode, func(t *testing.T) {
			d := &snapshotDB{t: t, mode: tc.mode, now: time.Now()}
			db := sql.OpenDB(d)
			defer db.Close()
			s, e := LoadSnapshot(context.Background(), db)
			if tc.mode == "success" {
				if e != nil || d.commits != 1 || d.rollbacks != 0 || s.Version != 7 || !s.ObservedAt.Equal(d.now) || len(s.Origins) != 2 || len(s.Edges) != 1 {
					t.Fatal(s, e, d)
				}
			} else {
				if e == nil || errors.Is(e, ErrSnapshotCapacity) != tc.capacity || d.commits != 0 || d.rollbacks != 1 || len(s.Origins) != 0 || len(s.Edges) != 0 {
					t.Fatal(s, e, d)
				}
			}
			if d.queries != tc.queries {
				t.Fatal(d.queries)
			}
		})
	}
}
