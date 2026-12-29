//go:build localdev && botworldtest

package interlude

import (
	"testing"
	"time"
)

func TestPartyCoins(t *testing.T) {
	db := botWorldDB(t, "TEST_PARTY_COINS_DB")
	ctx := t.Context()
	g := huntFixture(t, db, 2, false)()
	configureHunt(g, 2)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	w := localWorld{game: g, squad: make(map[*play]*localPartner), parties: make([]botParty, 2)}
	defer func() { must(w.close(ctx)) }()
	must(w.enter(ctx))
	b := &w.writes
	now := time.Now()
	g.ground.items = map[int32]*pile{}
	for i, s := range w.owned {
		s.writes = b
		id := int32(900000 + i)
		g.ground.items[id] = &pile{id: id, point: position(s.selected), item: 57, count: 7, owner: s.actor.id, at: now, duration: time.Minute}
	}
	claim := func() {
		t.Helper()
		for i, s := range w.owned {
			id := int32(900000 + i)
			must(s.pick(id, now))
			must(s.pick(id, now))
		}
		if len(b.pickups) != 6 || len(g.ground.items) != 6 {
			t.Fatal("missing or duplicate claim")
		}
		for _, p := range b.pickups {
			if len(p.shares) != 3 || p.roster == nil {
				t.Fatal("not grouped")
			}
		}
	}
	rollback := func() {
		t.Helper()
		if err := b.flush(ctx, g, 0); err == nil {
			t.Fatal("invalid batch accepted")
		}
		for _, p := range g.ground.items {
			if p.claimed || p.picker != nil {
				t.Fatal("claim not released")
			}
		}
		var rows int
		must(db.QueryRowContext(ctx, "SELECT count(*) FROM interlude_items WHERE item_id=57").Scan(&rows))
		if rows != 0 || len(g.ground.items) != 6 || len(b.pickups) != 0 {
			t.Fatal("partial award")
		}
		for _, s := range w.owned {
			if s.count(57) != 0 {
				t.Fatal("published on rollback")
			}
		}
	}
	claim()
	b.pickups = append(b.pickups, b.pickups[0])
	rollback()
	claim()
	b.pickups[0].shares[w.owned[0]]++
	rollback()
	claim()
	last := w.owned[5]
	user := last.user
	last.user = w.owned[0].user
	rollback()
	last.user = user
	// A stale local bag must not admit a 101st slot in the DB.
	claim()
	_, err := db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) SELECT $1,1870,1 FROM generate_series(1,100)", last.actor.id)
	must(err)
	rollback()
	_, err = db.ExecContext(ctx, "DELETE FROM interlude_items WHERE item_id=1870")
	must(err)
	// Force a failure after the UPSERT has written other recipients.
	_, err = db.ExecContext(ctx, `CREATE FUNCTION coin_fault() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN IF NEW.item_id=57 THEN RAISE EXCEPTION 'injected award failure' USING ERRCODE='23514'; END IF; RETURN NEW; END $$;
 CREATE TRIGGER coin_fault AFTER INSERT ON interlude_items FOR EACH ROW EXECUTE FUNCTION coin_fault()`)
	must(err)
	claim()
	rollback()
	_, err = db.ExecContext(ctx, "DROP TRIGGER coin_fault ON interlude_items")
	must(err)
	_, err = db.ExecContext(ctx, `CREATE CONSTRAINT TRIGGER coin_fault AFTER INSERT ON interlude_items DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION coin_fault()`)
	must(err)
	claim()
	rollback()
	_, err = db.ExecContext(ctx, "DROP TRIGGER coin_fault ON interlude_items")
	must(err)
	claim()
	expected := map[*play]int32{}
	for _, p := range b.pickups {
		for s, n := range p.shares {
			expected[s] += n
		}
	}
	must(b.flush(ctx, g, 0))
	must(b.flush(ctx, g, 0))
	if len(g.ground.items) != 0 {
		t.Fatal("pile survived")
	}
	var total int32
	for i, s := range w.owned {
		must(s.pick(int32(900000+i), now))
		var amount int32
		must(db.QueryRowContext(ctx, "SELECT quantity FROM interlude_items WHERE character_id=$1 AND item_id=57", s.actor.id).Scan(&amount))
		if amount != expected[s] || amount != s.count(57) || s.actor.roster().cursor.index != 0 {
			t.Fatal("incorrect allocation or item turn", amount, expected[s], s.actor.roster().cursor.index)
		}
		total += amount
		s.writes = nil
	}
	if total != 42 || len(b.pickups) != 0 {
		t.Fatal("duplicate or lost coins", total)
	}

	// Simulate disposal after an uncertain commit. Never unlock for replay.
	s := w.owned[0]
	s.writes = b
	v := &pile{id: 910000, point: position(s.selected), item: 57, count: 12, owner: s.actor.id, at: now, duration: time.Minute}
	g.ground.items[v.id] = v
	must(s.pick(v.id, now))
	if len(b.pickups) != 1 {
		t.Fatal("missing claim")
	}
	b.retireClaims(g, nil)
	must(s.pick(v.id, now))
	if len(g.ground.items) != 0 || len(b.pickups) != 0 || s.count(57) != expected[s] || v.picker != nil {
		t.Fatal("ambiguous pickup replayed or published")
	}
	s.writes = nil
}
