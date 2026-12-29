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
	if n.running || n.travel != 0 || !n.step.IsZero() || len(n.hate) != 1 || n.hate[s.actor] != 80 || n.victim != s.actor || n.enemy() != s.actor {
		t.Fatal("mirage redirected a hit or changed hate")
	}
}
