package interlude

import (
	"context"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func checkPetCare(t *testing.T, p gamePack) {
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx, _, conn, c := quest404Database(t)
	pos := p.classes[0].points[0]
	_, err := conn.ExecContext(ctx, "UPDATE interlude_characters SET pos_x=$2,pos_y=$3,pos_z=$4 WHERE object_id=$1", c.id, pos.x, pos.y, pos.z)
	must(err)
	g := &Game{gamePack: p, db: conn, q: storage.New(conn), reference: time.Now()}
	s := &play{ctx: ctx, user: c.owner, game: g, stream: &stream{Conn: &packetSink{}}}
	defer s.leave()
	must(s.list(ctx))
	send := func(b packet) { t.Helper(); must(s.process(ctx, b)) }
	send(packet{13}.ints(0))
	send(packet{3})
	for _, pair := range [][2]int32{{collarID, 1}, {2515, 1500}, {4038, 3}, {3500, 1}} {
		must(s.exchange(func(ctx context.Context, q *storage.Queries) error { return s.give(ctx, q, pair[0], pair[1]) }))
	}
	call := func(id int32) { send(packet{0x14}.ints(s.findItem(id).ObjectID, 0)) }
	call(collarID)
	pet := &s.career.pet
	if pet.fed != 1160 {
		t.Fatal("initial feeding", pet.fed)
	}
	put := func(id, amount int32) { send(packet{0x8b}.ints(s.findItem(id).ObjectID, amount)) }
	put(collarID, 1)
	put(2515, 1500)
	put(2515, -1)
	if len(pet.bag) != 0 || s.count(2515) != 1500 {
		t.Fatal("accepted invalid deposit")
	}
	put(2515, 3)
	put(2515, 2)
	if len(pet.bag) != 1 || pet.bag[0].Quantity != 5 || s.count(2515) != 1495 || pet.bag.weight() != 200 || len(pet.bag.list()) != 31 {
		t.Fatal("stacking", pet.bag)
	}
	// Fail the second SQL write after the owner's stack has been reduced.
	_, err = conn.ExecContext(ctx, "ALTER TABLE interlude_profession_pet_items ADD CONSTRAINT pet_test_failure CHECK (quantity<6)")
	must(err)
	if err = s.petInventoryRequest(packet{0x8b}.ints(s.findItem(2515).ObjectID, 1)); err == nil {
		t.Fatal("expected inventory rollback")
	}
	_, err = conn.ExecContext(ctx, "ALTER TABLE interlude_profession_pet_items DROP CONSTRAINT pet_test_failure")
	must(err)
	must(s.loadPetBag(ctx))
	must(s.loadBags(ctx))
	if s.count(2515) != 1495 || pet.bag[0].Quantity != 5 {
		t.Fatal("partial inventory transfer")
	}
	food := pet.bag[0].ObjectID
	send(packet{0x8c}.ints(food, 6, 0))
	send(packet{0x8c}.ints(food, 2, 0))
	if pet.bag[0].Quantity != 3 || s.count(2515) != 1497 {
		t.Fatal("withdrawal")
	}
	put(4038, 1)
	send(packet{0x8a}.ints(pet.bag[1].ObjectID))
	if pet.bag[1].Quantity != 1 {
		t.Fatal("wrong food eaten")
	}
	setFed := func(f int32) { must(s.changePet(func(r *petRow) error { r.Fed = f; return nil })) }
	setFed(640)
	must(s.petFeedTick(pet.feedAt.Add(-1)))
	if pet.fed != 640 {
		t.Fatal("early tick")
	}
	must(s.petFeedTick(pet.feedAt))
	if pet.fed != 638 || pet.bag[0].Quantity != 3 {
		t.Fatal("ate at exact threshold", pet.fed)
	}
	s.career.attack.ready = pet.feedAt.Add(time.Second)
	must(s.petFeedTick(pet.feedAt))
	if pet.fed != 734 || pet.bag[0].Quantity != 2 {
		t.Fatal("battle auto-feed", pet.fed)
	}
	s.career.attack.ready = time.Time{}
	send(packet{0x8a}.ints(food))
	if pet.fed != 834 || pet.bag[0].Quantity != 1 {
		t.Fatal("manual feeding")
	}
	setFed(2)
	s.pathDraw = func(int) int { return 30 }
	must(s.petFeedTick(pet.feedAt))
	if pet.fed != 0 || s.pet.id == 0 || pet.bag[0].Quantity != 1 {
		t.Fatal("zero must precede auto-feed")
	}
	send(packet{0x8a}.ints(food))
	if pet.fed != 100 || len(pet.bag) != 1 {
		t.Fatal("manual recovery")
	}
	send(packet{0x45}.ints(19, 0).bytes(0))
	if s.pet.id == 0 {
		t.Fatal("dismissed below forty percent")
	}
	setFed(1)
	foreign := pet.bag[0].ObjectID
	s.pathDraw = func(int) int { return 29 }
	must(s.petFeedTick(pet.feedAt))
	if s.pet.id != 0 || s.count(collarID) != 1 {
		t.Fatal("starvation did not unsummon")
	}
	call(3500)
	if len(pet.bag) != 0 {
		t.Fatal("inventory belongs to another control")
	}
	put(4038, 1)
	send(packet{0x8c}.ints(foreign, 1, 0))
	if len(pet.bag) != 1 || pet.bag[0].ItemID != 4038 {
		t.Fatal("foreign control item")
	}
	setFed(1)
	send(packet{0x8a}.ints(pet.bag[0].ObjectID))
	if pet.fed != min(int32(151), s.pet.template.stats["max_meal"]) {
		t.Fatal("hatchling food", pet.fed)
	}
	put(4038, 1)
	must(s.dismissPet())
	if !s.findItem(3500).def.noSale {
		t.Fatal("flute with stored food offered to merchant")
	}
	call(collarID)
	if pet.fed != 0 || len(pet.bag) != 1 || pet.bag[0].ItemID != 4038 {
		t.Fatal("wrong pet after recall")
	}
	setFed(1160)
	checkPetHunt(t, s)
}

func checkPetHunt(t *testing.T, s *play) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var n *npc
	var start point
	g := s.game.geo
	for _, group := range s.game.npcs {
		for _, mob := range group {
			if mob.raid != nil || mob.data.Type != "Monster" || mob.data.Level > 8 || mob.maxHP < 100 || mob.data.Reward.XP < 10 || mob.data.Stats.Attack.Reach < 40 || (n != nil && mob.id >= n.id) {
				continue
			}
			to := mob.point
			from := to
			from.x += 160
			h, ok := g.nearest(from)
			if !ok || h.mask == 0 {
				continue
			}
			from.z = h.z
			if !g.canSeeTarget(from, to) || !g.canMoveToTarget(from, to, geoPolicy{avoidObstructed: true, pathfinding: true}) {
				continue
			}
			n = &npc{id: mob.id, data: mob.data, point: to, hp: mob.maxHP, maxHP: mob.maxHP, respawn: mob.respawn}
			start = from

		}
	}
	if n == nil {
		t.Fatal("no field spawn")
	}
	t.Logf("pet vs %s (%d)", n.data.Name, n.data.ID)
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = start.x, start.y, start.z
	s.actor.here.Store(&presence{start, s.base().level})
	must(s.followPet())
	s.visible = map[int32]*npc{n.id: n}
	s.target = n.id
	s.pathDraw = func(limit int) int { return limit / 2 }
	order := func(id int32) { must(s.process(s.ctx, packet{0x45}.ints(id, 0).bytes(0))) }
	order(16)
	a := &s.career.attack
	if a.target != n || !a.hit.IsZero() || a.step.IsZero() {
		t.Fatal("no chase", n.data.ID)
	}
	order(17)
	if a.target != nil {
		t.Fatal("ignored stop")
	}
	order(16)
	when := a.step
	pet := &s.career.pet
	xp := pet.xp.current
	ownerHP := s.health
	counter := false
	for range 600 {
		when = when.Add(100 * time.Millisecond)
		must(s.duelTick(when))
		if n.hp == 0 {
			break
		}
		if n.hate[pet.actor] > 0 && !counter {
			hp := pet.hp
			roll := func(int32) int32 { return 0 }
			must(s.respondWithRoll(n, when, roll))
			if n.victim == pet.actor {
				must(s.respondWithRoll(n, n.hit, roll))
				counter = pet.hp < hp
			}
		}
	}
	must(s.syncPetReward())
	if !counter || n.hp != 0 || s.pet.pos == start || pet.xp.current <= xp || s.health != ownerHP || s.actor.progress.Load() == nil {
		t.Fatal("pet hunt", n.data.ID, n.hp, counter, s.pet.pos, start, pet.hp, pet.xp, xp, a.damage)
	}

	// Known ground object, reserved to another player, then released. A
	// duplicate pickup must not award the same stack twice.
	v := &pile{point: s.pet.pos, id: 0x31000001, item: 57, count: 12, owner: s.actor.id + 1, at: time.Now(), duration: time.Minute}
	s.game.ground.items[v.id] = v
	s.seen = map[int32]*pile{v.id: v}
	take := func() { must(s.process(s.ctx, packet{0x8f}.ints(v.id))) }
	take()
	if s.game.ground.items[v.id] != v || len(pet.bag) != 1 {
		t.Fatal("stole protected loot")
	}
	v.owner = s.actor.id
	take()
	take()
	if s.game.ground.items[v.id] != nil || len(pet.bag) != 2 || pet.bag[1].ItemID != 57 || pet.bag[1].Quantity != 12 {
		t.Fatal("ground pickup", pet.bag)
	}
}

func TestPetBagCapacity(t *testing.T) {
	b := make(petBag, 12)
	b[0].ItemID = 57
	if b.fits(57, itemDef{}) || b.fits(2515, itemDef{stackable: true}) || !b.fits(57, itemDef{stackable: true}) || !b[:11].fits(2515, itemDef{}) {
		t.Fatal("capacity must count slots, not units")
	}
}
