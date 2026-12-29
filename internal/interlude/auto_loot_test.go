package interlude

import (
	"testing"
	"time"
)

func TestLootWeight(t *testing.T) {
	items := bag{{def: itemDef{weight: 10}}}
	items[0].Quantity = 2
	if !fitsLootWeight(items, 30, itemDef{weight: 5}, 2) || fitsLootWeight(items, 30, itemDef{weight: 5}, 3) || !fitsLootWeight(items, 10, itemDef{}, 400) {
		t.Fatal("weight limits")
	}
}

func TestPendingLoot(t *testing.T) {
	g := &Game{autoLoot: true}
	s := &play{game: g}
	s.actor = &participant{id: 11}
	a, b, c := &pile{owner: 12}, &pile{}, &pile{owner: 13}
	s.dispatchLoot([]*pile{a, b, c})
	if len(g.ground.items) != 0 {
		t.Fatal("published before delivery")
	}
	now := time.Now()
	for id, expected := range map[int32]*pile{11: b, 12: a} {
		got := g.ground.takePending(id, now)
		if len(got) != 1 || got[0] != expected || len(g.ground.takePending(id, now)) != 0 {
			t.Fatal(id, got)
		}
	}
	if len(g.ground.takePending(14, now.Add(time.Minute))) != 0 || len(g.ground.items) != 1 || g.ground.items[c.id] != c {
		t.Fatal("missing offline owner's loot")
	}
}

func checkAutoLoot(t *testing.T, s *play, n *npc, now time.Time) {
	t.Helper()
	g := s.game
	g.autoLoot = true
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	qty := func(id int32) int32 {
		var sum int32
		for _, h := range s.bag() {
			if h.ItemID == id {
				sum += h.Quantity
			}
		}
		return sum
	}
	add := func(id, count int32) *pile {
		v := planPile(n, s.actor.id, now, id, count, &g.gamePack)
		v.point = position(s.selected)
		must(s.awardKill(nil, false, nil, []*pile{v}, nil))
		s.dispatchLoot([]*pile{v})
		return v
	}
	gold, material, weapon := qty(57), qty(1864), qty(11)
	s.boosts = nil
	add(57, 400)
	add(1864, 9)
	add(11, 2)
	add(8613, 1)
	sink := s.Conn.(*packetSink)
	sink.buf.Reset()
	s.move.path = []point{{x: 42}}
	must(s.syncLoot(now))
	if qty(57) != gold+400 || qty(1864) != material+9 || qty(11) != weapon+2 || qty(8613) != 0 || len(s.boosts) != 2 || len(s.move.path) != 1 {
		t.Fatal("automatic receipt", qty(57), qty(1864), qty(11), len(s.boosts))
	}
	s.move.path = nil
	for frames := sink.buf.Bytes(); len(frames) > 0; {
		size := int(le.Uint16(frames))
		switch frames[2] {
		case 11, 12, 13, 0x47:
			t.Fatal("unexpected ground or stop packet", frames[2])
		}
		frames = frames[size:]
	}
	must(s.syncLoot(now))
	if qty(57) != gold+400 {
		t.Fatal("duplicate payment")
	}
	_, err := g.db.ExecContext(s.ctx, `INSERT INTO interlude_items(character_id,item_id,quantity) SELECT $1,11,1 FROM generate_series(1,$2::integer)`, s.actor.id, 100-len(s.bag()))
	must(err)
	must(s.loadBags(s.ctx))
	if len(s.bag()) != 100 {
		t.Fatal("fixture capacity")
	}
	overflow := add(11, 1)
	add(57, 5)
	must(s.syncLoot(now))
	if len(s.bag()) != 100 || qty(57) != gold+405 || overflow.id == 0 || s.seen[overflow.id] != overflow || len(g.ground.items) != 1 {
		t.Fatal("overflow", len(s.bag()), qty(57), len(g.ground.items))
	}
	must(s.pick(overflow.id, now))
	if overflow.claimed {
		t.Fatal("manual pickup bypassed capacity")
	}
	var left int
	must(g.db.QueryRowContext(s.ctx, "SELECT count(*) FROM public.visible_loot WHERE token=$1", overflow.token).Scan(&left))
	if left != 1 {
		t.Fatal("overflow not durable")
	}
}
