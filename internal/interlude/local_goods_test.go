//go:build localdev && botworldtest

package interlude

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

// The real local PostgreSQL finishes the transaction. Only the driver
// acknowledgement is lost. No retry or fake inventory implementation.
type lostReply struct {
	driver.Connector
	abort, offline bool
}
type lostConn struct {
	*stdlib.Conn
	fault lostReply
}
type lostTx struct {
	driver.Tx
	abort bool
}

func (l lostReply) Connect(ctx context.Context) (driver.Conn, error) {
	c, err := l.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return &lostConn{c.(*stdlib.Conn), l}, nil
}
func (c *lostConn) BeginTx(ctx context.Context, o driver.TxOptions) (driver.Tx, error) {
	tx, e := c.Conn.BeginTx(ctx, o)
	if e != nil {
		return nil, e
	}
	return lostTx{tx, c.fault.abort}, nil
}
func (c *lostConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if c.fault.offline && strings.Contains(query, "pg_xact_status") {
		return nil, io.ErrUnexpectedEOF
	}
	return c.Conn.QueryContext(ctx, query, args)
}
func (t lostTx) Commit() error {
	var e error
	if t.abort {
		e = t.Rollback()
	} else {
		e = t.Tx.Commit()
	}
	if e != nil {
		return e
	}
	return driver.ErrBadConn
}

func TestPartyGoods(t *testing.T) {
	const env = "TEST_PARTY_GOODS_DB"
	db := botWorldDB(t, env)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := pgx.ParseConfig(os.Getenv(env))
	must(err)
	g := huntFixture(t, db, 2, false)()
	configureHunt(g, 2)
	g.defs[1870] = itemDef{slot: -1, stackable: true}
	g.defs[1] = itemDef{slot: 7, weaponType: "SWORD"}
	w := localWorld{game: g, squad: make(map[*play]*localPartner), parties: make([]botParty, 2)}
	defer func() { must(w.close(ctx)) }()
	must(w.enter(ctx))
	b := &w.writes
	now := time.Now()
	g.ground.items = map[int32]*pile{}
	for _, s := range w.owned {
		s.writes = b
	}
	var next int32 = 900000
	put := func(s *play, item, n int32) *pile {
		next++
		v := &pile{id: next, point: position(s.selected), item: item, count: n, owner: s.actor.id, at: now, duration: time.Minute}
		g.ground.items[next] = v
		return v
	}
	a, z := w.owned[0], w.owned[3]
	r := a.actor.roster()
	cursor := r.cursor
	list := []*pile{put(a, 1870, 3), put(a, 1, 2), put(a, 1870, 5), put(a, 1870, 7), put(z, 1870, 4), put(z, 1, 1), put(z, 57, 9)}
	claim := func() {
		t.Helper()
		for _, v := range list {
			s := w.owners[v.owner]
			must(s.pick(v.id, now))
			must(s.pick(v.id, now))
		}
		if len(b.pickups) != len(list) {
			t.Fatal("missing or duplicate claims", len(b.pickups))
		}
	}
	fault := func(abort, offline bool) error {
		bad := sql.OpenDB(lostReply{stdlib.GetConnector(*cfg), abort, offline})
		defer func() { g.db = db; must(bad.Close()) }()
		g.db = bad
		return b.flush(ctx, g, 0)
	}
	check := func(materials, equipment, coins int64) {
		t.Helper()
		var mat, gear, money, wrong int64
		must(db.QueryRowContext(ctx, `SELECT coalesce(sum(quantity) FILTER(WHERE item_id=1870),0),count(DISTINCT object_id) FILTER(WHERE item_id=1),coalesce(sum(quantity) FILTER(WHERE item_id=57),0),count(*) FILTER(WHERE item_id=1 AND quantity<>1) FROM interlude_items`).Scan(&mat, &gear, &money, &wrong))
		if mat != materials || gear != equipment || money != coins || wrong != 0 {
			t.Fatal("incorrect DB totals", mat, gear, money, wrong)
		}
	}
	claim()
	b.pickups = append(b.pickups, b.pickups[0])
	if b.flush(ctx, g, 0) == nil {
		t.Fatal("duplicate pickup accepted")
	}
	check(0, 0, 0)
	claim()
	must(fault(false, false))
	check(19, 3, 9)
	if cursor.index != 1 || len(g.ground.items) != 0 {
		t.Fatal("wrong turn after commit", cursor.index)
	}
	if w.owners[r.members[1].id].count(1870) != 10 {
		t.Fatal("did not merge material")
	}
	for _, v := range list {
		must(w.owners[v.owner].pick(v.id, now))
	}
	must(b.flush(ctx, g, 0))
	check(19, 3, 9)
	// Update an existing stack, preserving its identity across a reload.
	target := w.owners[r.members[0].id]
	id := target.findItem(1870).ObjectID
	list = []*pile{put(a, 1, 1), put(a, 1870, 6)}
	claim()
	must(b.flush(ctx, g, 0))
	check(25, 4, 9)
	if target.count(1870) != 11 || target.findItem(1870).ObjectID != id {
		t.Fatal("wrong stack")
	}
	for _, s := range w.owned {
		before := map[int32]int32{}
		for _, h := range s.bag() {
			before[h.ObjectID] = h.Quantity
		}
		must(s.loadBags(ctx))
		if len(s.bag()) != len(before) {
			t.Fatal("inventory length after reload")
		}
		for _, h := range s.bag() {
			if before[h.ObjectID] != h.Quantity {
				t.Fatal("reload changed item", h)
			}
		}
	}
	list = []*pile{put(a, 1, 101)}
	claim()
	must(b.flush(ctx, g, 0))
	if list[0].claimed || g.ground.items[next] == nil || cursor.index != 0 {
		t.Fatal("capacity refusal")
	}
	check(25, 4, 9)
	// Lose both the acknowledgement and the independent status probe.
	refused := list[0]
	list = []*pile{put(a, 1870, 2), put(a, 1, 1), refused}
	claim()
	if e := fault(false, true); !errors.Is(e, errPartyCommit) {
		t.Fatal("expected ambiguous commit", e)
	}
	for _, v := range list {
		if v == refused {
			if g.ground.items[v.id] != v || v.claimed {
				t.Fatal("unwritten item lost")
			}
			continue
		}
		if g.ground.items[v.id] != nil || v.picker != nil {
			t.Fatal("unsafe publication")
		}
		must(a.pick(v.id, now))
	}
	must(b.flush(ctx, g, 0))
	check(27, 5, 9)
	if cursor.index != 0 || len(b.pickups) != 0 {
		t.Fatal("unknown commit advanced cursor or replayed")
	}
	for _, s := range w.owned {
		s.writes = nil
	}
	// A lost reply followed by a confirmed abort must also survive the
	// owner loop stopping. Restore the exact shares only on restart.
	must(recoverLoot(ctx, g))
	check(27, 5, 9)
	a.writes = b
	list = []*pile{put(a, 1870, 3), put(a, 1, 1)}
	claim()
	if e := fault(true, false); !errors.Is(e, errPartyCommit) {
		t.Fatal("aborted delivery not reserved for restart", e)
	}
	if cursor.index != 0 {
		t.Fatal("advanced cursor on rollback")
	}
	for _, p := range list {
		if g.ground.items[p.id] != nil || p.picker != nil {
			t.Fatal("reoffered pending loot")
		}
	}
	check(27, 5, 9)
	a.writes = nil
	must(recoverLoot(ctx, g))
	must(recoverLoot(ctx, g))
	check(30, 6, 9)
	v := put(a, 57, 9)
	a.cell = cellID(v.point)
	must(a.saveVisible(now))
	if !v.saved {
		t.Fatal("missing visible party drop")
	}
	must(a.pick(v.id, now))
	must(a.pick(v.id, now))
	check(30, 6, 18)
	if err := a.shareDrop(r, map[int32]int32{57: 9}, v.point, false, v); err == nil {
		t.Fatal("consumed twice")
	}
	check(30, 6, 18)
	t.Log("visible party pickup consumed once")
	t.Log("verified PostgreSQL rollback, lost COMMIT reply, failed outcome probe, unique gear and material stacks")
}
