package interlude

import (
	"slices"
	"testing"
	"time"
)

func checkMagicField(t *testing.T, s *play, d skillDefinition) {
	t.Helper()
	s.ready = time.Time{}
	s.mp = 1500
	delete(s.boosts, 5105)
	p := position(s.selected)
	cast := func(x int32) {
		if err := s.process(t.Context(), packet{0xd0, 0x2f, 0}.ints(x, p.y, p.z, d.ID, 0).bytes(0)); err != nil {
			t.Fatal(err)
		}
	}
	before := s.count(8876)
	reject := func(x int32) {
		cast(x)
		if len(s.pending) != 0 || s.mp != 1500 || before != s.count(8876) {
			t.Fatal("field accepted", d.ID)
		}
	}
	reject(p.x)
	chargeGroundSpell(t, s, func() {
		if d.ID == 1422 {
			reject(p.x)
			return
		}
		s.actor.match.Store(&matchSeat{olympiad: true})
		reject(p.x + 16)
		s.actor.match.Store(nil)
		reject(p.x + 901)
		cast(p.x + 16)
	})
	if d.ID == 1422 {
		reject(p.x + 901)
		cast(p.x + 16)
	}
	if len(s.pending) != 1 || s.count(8876) != before-1 {
		t.Fatal("field cost", d.ID, s.mp, s.count(8876))
	}
	want, mp := int32(13028), int32(1427)
	if d.ID == 1424 {
		want, mp = 13030, 1360
	}
	end := s.ready
	for range 2 {
		if len(s.pending) != 1 {
			t.Fatal("missing field impact")
		}
		h := s.pending[0]
		s.pending = nil
		if err := s.elementImpact(h, h.at, func(int) int { t.Fatal("damage roll"); return 0 }); err != nil {
			t.Fatal(err)
		}
	}
	if s.mp != mp || len(s.pending) != 0 {
		t.Fatal("mana", s.mp)
	}
	list := s.game.spirits.snapshot(end.Add(15*time.Second - time.Nanosecond))
	if len(list) != 1 {
		t.Fatal("fields", len(list))
	}
	n := list[0]
	if n.fieldOwner != s.selected.ObjectID || n.data.ID != want || n.location() != (point{p.x + 16, p.y, p.z}) || n.monster() || s.visible[n.id] != n {
		t.Fatal("wrong field", n.id, n.data.ID)
	}
	if err := s.action(packet{4}.ints(n.id, p.x, p.y, p.z).bytes(0), end); err != nil || s.target == n.id {
		t.Fatal("targetable", err)
	}
	observer := &play{inside: true, game: s.game, selected: &character{ObjectID: 777, PosX: p.x, PosY: p.y, PosZ: p.z}, stream: &stream{Conn: &packetSink{}}}
	if err := observer.syncNPCs(); err != nil || observer.visible[n.id] != n {
		t.Fatal("missing field for observer", err)
	}
	if s.timestamps[d.ID].ReuseMS != 1800000 {
		t.Fatal("not static reuse")
	}
	if len(s.game.spirits.snapshot(end.Add(15*time.Second))) != 0 {
		t.Fatal("despawn")
	}
	if err := observer.syncNPCs(); err != nil || observer.visible[n.id] != nil {
		t.Fatal("stale field", err)
	}
	delete(s.boosts, 5105)
}

func TestOffenseMirage(t *testing.T) {
	s := spellFixture(t, skillDefinition{}, 3)
	n := s.visible[29]
	n.data.Level = 44
	n.data.Stats.Int = 30
	s.visible[31].x += 10000
	s.pet.id = 40
	s.pet.pos = n.point
	var ids []int32
	for i := 0; i < 4; i++ {
		ids = append(ids, s.mirageTarget(n, func(count int) int {
			if count != 4 {
				t.Fatal("candidates", count)
			}
			return i
		}))
	}
	if !slices.Equal(ids, []int32{1, 2, 30, 40}) {
		t.Fatal(ids)
	}
	n.hate = map[*participant]int64{s.actor: 80}
	n.victim = s.actor
	n.running = true
	n.travel = 0.8
	w := &attackSkill{id: 1213, activation: 20, magicLevel: 44}
	now := time.Now()
	s.instantArea(n, w, now, func(limit int) int {
		if limit != 100 {
			t.Fatal("unexpected target roll")
		}
		return 20
	})
	if !n.running || n.travel != 0.8 {
		t.Fatal("mirage at exclusive threshold")
	}
	s.instantArea(n, w, now, func(limit int) int {
		if limit == 100 {
			return 19
		}
		return 2
	})
	if n.attackTarget != 30 || n.running || n.travel != 0 || !n.step.IsZero() || len(n.hate) != 1 || n.hate[s.actor] != 80 || n.victim != s.actor || n.enemy() != s.actor {
		t.Fatal("mirage redirected a hit or changed hate")
	}
}

func checkSymbol(t *testing.T, s *play, d skillDefinition) {
	t.Helper()
	s.ready = time.Time{}
	s.mp = 1500
	p := position(s.selected)
	ground := d.ID == 455
	cast := func(onGround bool, x int32) {
		b := packet{0x2f}
		if onGround {
			b = packet{0xd0, 0x2f, 0}.ints(x, p.y, p.z)
		}
		if err := s.process(s.ctx, b.ints(d.ID, 0).bytes(0)); err != nil {
			t.Fatal(err)
		}
	}
	reject := func(onGround bool, x int32) {
		cast(onGround, x)
		if len(s.pending) != 0 || s.mp != 1500 || s.count(8875) != 1 {
			t.Fatal("invalid symbol accepted", d.ID)
		}
	}
	reject(ground, p.x)
	chargeField(t, s, 88, 426, 5104, func() {
		reject(!ground, p.x)
		if ground {
			reject(true, p.x+901)
		}
		s.actor.match.Store(&matchSeat{olympiad: true})
		reject(ground, p.x)
		s.actor.match.Store(nil)
		cast(ground, p.x+16)
	})
	if len(s.pending) != 1 || s.mp != 1464 || s.count(8875) != 0 || s.timestamps[d.ID].ReuseMS != 1800000 || s.ready.Sub(s.pending[0].at) != 400*time.Millisecond || d.Attack.hit != 5000 {
		t.Fatal("symbol cost or timing", d.ID, s.mp, s.count(8875))
	}
	for range 2 {
		h := s.pending[0]
		s.pending = nil
		if err := s.elementImpact(h, h.at, func(int) int { t.Fatal("unexpected damage"); return 0 }); err != nil {
			t.Fatal(err)
		}
	}
	life := 120 * time.Second
	if ground {
		p.x += 16
		life = 15 * time.Second
	}
	end := s.ready.Add(life)
	list := s.game.spirits.snapshot(end.Add(-time.Nanosecond))
	if s.mp != 1420 || len(list) != 1 || list[0].data.ID != 13018+d.ID-454 || list[0].fieldOwner != s.selected.ObjectID || list[0].location() != p || len(s.game.spirits.snapshot(end)) != 0 {
		t.Fatal("symbol point", d.ID, s.mp, len(list))
	}
	delete(s.boosts, 5104)
}

func TestMadnessAttackIntention(t *testing.T) {
	s := spellFixture(t, skillDefinition{}, 2)
	n := s.visible[29]
	n.data.Level = 20
	n.data.Stats.Int = 30
	n.provoke(s.actor)
	n.hate[s.actor] = 204
	n.victim = s.actor
	n.amount = 37
	now := time.Now()
	n.hit = now.Add(time.Second)
	n.ready = now.Add(2 * time.Second)
	if n.thinkAttackTarget() != s.actor {
		t.Fatal("initial target")
	}
	w := &attackSkill{id: 1105, rank: 1, magicLevel: 20, activation: 20}
	cast := func(chance, index int) {
		s.instantArea(n, w, now, func(limit int) int {
			if limit == 100 {
				return chance
			}
			if limit != 3 || chance >= 20 {
				t.Fatal("unexpected target roll", limit)
			}
			return index
		})
	}
	cast(20, 1)
	if n.attackTarget != s.actor.id {
		t.Fatal("failed roll redirected intention")
	}
	cast(19, 1)
	if n.attackTarget != 2 || n.victim != s.actor || n.amount != 37 || !n.hit.Equal(now.Add(time.Second)) {
		t.Fatal("player target or scheduled hit")
	}
	cast(19, 2)
	if n.attackTarget != 30 || len(n.hate) != 1 || n.hate[s.actor] != 204 || len(n.damage) != 0 {
		t.Fatal("NPC intention changed hate")
	}
	if err := s.respondWithRoll(n, now, func(int32) int32 { t.Fatal("early attack"); return 0 }); err != nil {
		t.Fatal(err)
	}
	if n.attackTarget != s.actor.id || n.victim != s.actor || n.amount != 37 {
		t.Fatal("think did not reselect highest threat")
	}
	n.magic = &monsterMagic{target: s.actor}
	cast(19, 1)
	if n.attackTarget != s.actor.id || n.magic.target != s.actor {
		t.Fatal("changed active cast")
	}
	n.magic = nil
	cast(19, 1)
	s.actor.here.Store(nil)
	if n.thinkAttackTarget() != nil || n.attackTarget != 0 {
		t.Fatal("retained target without hate")
	}
}
