package interlude

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestQACGradeFirstRings(t *testing.T) {
	s, m, n := qaRingHunt(t)
	g := s.game
	s.bags[1] = s.bag()[:1]
	g.geo = qaGateTerrain(t, [2]int32{23, 20})
	qaHuntersPack(t, s, m, n)
	end := qaLakinRoad[len(qaLakinRoad)-1]
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = end.x, end.y, end.z
	s.visible = map[int32]*npc{n.id: n}
	s.actor.here.Store(&presence{end, 44})
	db := qaDropDB(t)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(query string, args ...any) { t.Helper(); _, err := db.ExecContext(ctx, query, args...); must(err) }
	qaSupplyTables(exec)
	exec("INSERT INTO interlude_characters VALUES(1,$1,57,4400)", s.user)
	exec("INSERT INTO interlude_training VALUES (1,172,4),(1,248,2)")
	exec("INSERT INTO interlude_recipes VALUES (1,21)")
	exec("INSERT INTO interlude_items(character_id,item_id,quantity,equipped_slot) VALUES(1,7001,1,7)")
	g.db, g.q, g.autoLoot = db, storage.New(db), true
	g.kits = map[int32]json.RawMessage{}
	must(s.loadBags(ctx))
	must(s.recipeRequest(packet{0xac}.ints(0)))
	p := &huntingParty{members: []*play{s}, campus: m}
	now := time.Now()
	for i := 0; i < 3; i++ {
		if p.qaSmithMaterial() != 883 || p.qaLakinTarget(s, now) != n {
			t.Fatal("no source", i, s.candidateScore()(883))
		}
		s.qaStartRing(m, n, now)
		if (s.qaCrystal.source == n.id) != (i == 2) {
			t.Fatal("wrong crystal candidate", i)
		}
		ring := qaLakinRoll(s, n, .00035)
		if ring.ID != 883 {
			t.Fatal("no ring")
		}
		v := &pile{item: ring.ID, count: ring.Min, source: n.id, owner: s.actor.id, at: now, point: n.location(), duration: 5 * time.Minute, token: newDropToken()}
		must(s.exchange(func(ctx context.Context, q *storage.Queries) error { return saveKillDrops(ctx, q, []*pile{v}) }))
		v.saved = true
		s.qaMarkDrop([]*pile{v})
		must(s.shareDrop(nil, map[int32]int32{v.item: v.count}, end, false, v))
		must(s.loadBags(ctx))
		if i < 2 {
			if s.qaCrystal.receipt.ObjectID != 0 || s.qaCSpare() || p.qaSmithMaterial() != 0 {
				t.Fatal("premature spare", i)
			}
			id := s.gearUpgrade()
			if id != int32(i+2) {
				t.Fatal("upgrade", i, id)
			}
			must(s.wearUpgrade(id, func(b packet) error { return s.changeGear(ctx, b) }))
			must(s.loadBags(ctx))
		} else {
			if s.qaCrystal.receipt.ObjectID != 4 || s.gearUpgrade() != 0 {
				t.Fatal("wrong surplus")
			}
			must(s.qaCrystallize(time.Now()))
			must(s.loadBags(ctx))
		}
		var worn int
		must(db.QueryRowContext(ctx, "SELECT count(*) FROM interlude_items WHERE item_id=883 AND ((object_id=2 AND equipped_slot=4) OR (object_id=3 AND equipped_slot=5))").Scan(&worn))
		if worn != min(i+1, 2) || s.count(883) != 0 {
			t.Fatal("wrong rings", i, worn)
		}
	}
	if s.count(1459) != 41 || p.qaSmithMaterial() != 0 {
		t.Fatal("wrong crystal count", s.count(1459))
	}
}
