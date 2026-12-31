package interlude

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"

	"l2solo/internal/storage"
)

type tombDriver struct {
	driver.Connector
	conn *tombConn
}

func (d tombDriver) Connect(context.Context) (driver.Conn, error) { return d.conn, nil }

type tombConn struct {
	driver.Conn
	fail                       bool
	writes, commits, rollbacks int
}

func (c *tombConn) Begin() (driver.Tx, error) { return c, nil }
func (c *tombConn) Close() error              { return nil }
func (c *tombConn) Commit() error             { c.commits++; return nil }
func (c *tombConn) Rollback() error           { c.rollbacks++; return nil }
func (c *tombConn) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	if !strings.Contains(query, "UPDATE public.four_sepulchers") {
		return nil, errors.New("unexpected statement")
	}
	c.writes++
	if c.fail {
		return driver.RowsAffected(0), nil
	}
	return driver.RowsAffected(1), nil
}

func TestTombKillRollback(t *testing.T) {
	for _, fail := range []bool{false, true} {
		c := &tombConn{fail: fail}
		db := sql.OpenDB(tombDriver{conn: c})
		s := &play{ctx: t.Context(), game: &Game{db: db, q: storage.New(db)}}
		called := false
		k := &tombKill{r: &tombRoom{}, relic: func(context.Context, *storage.Queries) error { called = true; return nil }}
		err := s.commitKill(nil, false, nil, nil, nil, k)
		if closeErr := db.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
		if !called || c.writes != 1 || c.commits+c.rollbacks != 1 || fail && (c.rollbacks != 1 || !errors.Is(err, errRefused)) || !fail && (c.commits != 1 || err != nil) {
			t.Fatal(c, err)
		}
	}
}
func TestTombKillCommitWitness(t *testing.T) {
	r := &tombRoom{rev: 4}
	if ok, err := r.outcome(4, false); ok || err != nil {
		t.Fatal("rollback")
	}
	if ok, err := r.outcome(5, true); !ok || err != nil {
		t.Fatal("committed")
	}
	for _, rev := range []int{3, 5, 6} {
		if ok, err := r.outcome(rev, false); ok || err == nil {
			t.Fatal("ambiguous revision", rev)
		}
	}
}
