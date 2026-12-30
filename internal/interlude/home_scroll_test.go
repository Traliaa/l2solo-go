package interlude

import (
	"bytes"
	"os"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestHomeScrollSession(t *testing.T) {
	root := os.Getenv("TEST_CT0_TRAVEL")
	if root == "" {
		t.Skip("requires private CT0 pack and disposable PostgreSQL")
	}
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	if (os.Getenv("CT0_PROFESSIONS_DIR") != "") != (p.careers != nil) {
		t.Fatal("wrong pack")
	}
	ctx, _, db, c := quest404Database(t)
	g := &Game{gamePack: p, db: db, q: storage.New(db), reference: time.Now()}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var s *play
	login := func() {
		t.Helper()
		if s != nil {
			s.leave()
		}
		s = &play{game: g, user: c.owner, ctx: ctx, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		if !s.inside || (s.career != nil) != (p.careers != nil) {
			t.Fatal("login")
		}
	}
	defer func() {
		if s != nil {
			s.leave()
		}
	}()
	use := func(oid int32) { t.Helper(); must(s.process(ctx, packet{0x14}.ints(oid, 0))) }
	for i, origin := range []point{{-84200, 244566, -3728}, {46915, 51441, -2976}, {9723, 15576, -4568}, {-45208, -112502, -240}, {115158, -178170, -880}} {
		item := int32(7554 + i)
		var oid int32
		must(db.QueryRowContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,1) RETURNING object_id", c.id, item).Scan(&oid))
		login()
		from := position(s.selected)
		sink := &s.Conn.(*packetSink).buf
		sink.Reset()
		start := time.Now()
		use(oid)
		if len(s.pending) != 1 || s.count(item) != 0 {
			t.Fatalf("UseItem %d pending=%d quantity=%d", item, len(s.pending), s.count(item))
		}
		due := s.pending[0].at
		if due.Before(start.Add(20*time.Second)) || due.After(time.Now().Add(20*time.Second)) {
			t.Fatal("duration")
		}
		use(oid)
		if bytes.Count(sink.Bytes(), packet{0x6d}.ints(0, 20000, 20000)) != 1 || !bytes.Contains(sink.Bytes(), packet{0x48}.ints(c.id, c.id, 2214, int32(i+1), 20000)) {
			t.Fatal("cast packets")
		}
		must(s.tick(due.Add(-time.Millisecond)))
		if position(s.selected) != from {
			t.Fatal("early")
		}
		must(s.tick(due))
		at := position(s.selected)
		if absDelta(at.x, origin.x) > 50 || absDelta(at.y, origin.y) > 50 || absDelta(at.z, origin.z) > 100 {
			t.Fatal(item, at, origin)
		}
		var saved point
		must(db.QueryRowContext(ctx, "SELECT pos_x,pos_y,pos_z FROM interlude_characters WHERE object_id=$1", c.id).Scan(&saved.x, &saved.y, &saved.z))
		if saved != at {
			t.Fatal("not saved", saved, at)
		}
		floor, ok := p.geo.entrySurface(at)
		if !ok {
			t.Fatal("invalid destination", at)
		}
		login()
		at.z = floor.z
		if position(s.selected) != at || s.count(item) != 0 {
			t.Fatal("relogin", item, position(s.selected), at)
		}
		t.Log(item, at)
	}

	var oid int32
	must(db.QueryRowContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,7554,1) RETURNING object_id", c.id).Scan(&oid))
	login()
	from := position(s.selected)
	denied := func() {
		t.Helper()
		use(oid)
		if len(s.pending) != 0 || s.count(7554) != 1 {
			t.Fatal("forbidden scroll", position(s.selected))
		}
	}
	for _, at := range []point{{-114000, -250000, -3000}, {-116000, -251000, -3000}, {-113000, -251000, -3000}, {185000, -10000, -5300}, {55000, 219000, -3000}} {
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = at.x, at.y, at.z
		denied()
	}
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = from.x, from.y, from.z
	s.mount = 12621
	denied()
	s.mount = 0
	s.boosts = map[int32]herbEffect{1: {group: "TURN_FLEE", until: time.Now().Add(time.Minute)}}
	denied()
	delete(s.boosts, 1)
	for _, oly := range []bool{false, true} {
		s.seat = &matchSeat{olympiad: oly}
		s.actor.match.Store(s.seat)
		denied()
		s.actor.match.Store(nil)
		s.seat = nil
	}
	use(oid)
	if len(s.pending) != 1 {
		t.Fatal("missing cast")
	}
	due := s.ready
	must(s.process(ctx, packet{0x37}.short(0)))
	if len(s.pending) != 0 || !s.ready.IsZero() {
		t.Fatal("cancel failed")
	}
	must(s.tick(due))
	login()
	if s.count(7554) != 0 || position(s.selected) != from {
		t.Fatal("interrupted scroll", position(s.selected), from)
	}
	use(oid)
	if len(s.pending) != 0 {
		t.Fatal("stale use")
	}

	// A concurrent inventory change must prevent the cast even with an old client list.
	must(db.QueryRowContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,7554,1) RETURNING object_id", c.id).Scan(&oid))
	login()
	_, err = db.ExecContext(ctx, "DELETE FROM interlude_items WHERE character_id=$1 AND object_id=$2", c.id, oid)
	must(err)
	use(oid)
	if len(s.pending) != 0 {
		t.Fatal("cast without item")
	}
	must(db.QueryRowContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,7554,1) RETURNING object_id", c.id).Scan(&oid))
	login()
	use(oid)
	if len(s.pending) != 1 {
		t.Fatal("cast before logout")
	}
	login()
	if s.count(7554) != 0 || position(s.selected) != from || len(s.pending) != 0 {
		t.Fatal("logout during cast")
	}
}
