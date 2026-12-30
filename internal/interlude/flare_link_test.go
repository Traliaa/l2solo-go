package interlude

import (
	"testing"
	"time"
)

func checkLinkAndFlareLessons(t *testing.T, p gamePack) {
	s := play{game: &Game{gamePack: p}}
	for _, tc := range []struct{ class, id, ranks int32 }{{12, 1231, 28}, {27, 1231, 28}, {13, 1159, 22}, {40, 1159, 22}} {
		cls := p.classes[tc.class]
		seen := map[int32]bool{}
		for _, v := range s.lessons(cls, nil) {
			if v.ID != tc.id {
				continue
			}
			w := v.Def.Attack
			if seen[v.Level] || v.Level < 1 || v.Level > tc.ranks || w == nil || w.rank != v.Level || w.cost <= 0 || w.initial <= 0 || w.hate <= 0 || w.reuse <= 0 || !combatBook(v) || linkOrFlareLesson(16, v) {
				t.Fatal(tc, v.Level)
			}
			seen[v.Level] = true
			cls.training = []skillLearn{v}
			offered := func(level, known int32) bool {
				cls.level = level
				return len(s.lessons(cls, map[int32]int32{v.ID: known})) == 1
			}
			if !offered(v.Required, v.Level-1) || offered(v.Required-1, v.Level-1) || offered(v.Required, v.Level) || v.Level > 1 && offered(v.Required, v.Level-2) {
				t.Fatal("prerequisites", tc, v.Level)
			}
			if v.Level == 1 {
				cls.training[0].Books = nil
				if offered(v.Required, 0) {
					t.Fatal("missing spellbook", tc)
				}
			}
		}
		if int32(len(seen)) != tc.ranks {
			t.Fatal(tc, len(seen))
		}
	}
}

func TestDeathLinkPower(t *testing.T) {
	w := attackSkill{id: 1159, power: 87}
	for hp, want := range map[float64]float64{100: 0, 75: 43.5, 50: 87, 25: 130.5, 12.5: 152.25} {
		if got := w.magicPower(hp, 100); got != want || w.power != 87 {
			t.Fatal(hp, got)
		}
	}
}

func TestFlarePvPMagic(t *testing.T) {
	now := time.Now()
	w := &attackSkill{id: 1231, rank: 1, power: 39, element: -1, magicLevel: 38}
	d := skillDefinition{ID: w.id, DisplayLevel: w.rank, Attack: w}
	s := spellFixture(t, d, 1)
	s.game.classes[12] = template{training: []skillLearn{{Def: d}}}
	stats, _, _ := s.attributes()
	stats.magic = 100
	stats.spread = 0
	v := &peerView{mDef: 91, level: 38}
	hit := func(at time.Time) int32 {
		dmg, _ := s.matchDamage(at, stats, v, w, pvpMagic, 1, 1, func(n int32) int32 { return n / 2 })
		return dmg
	}
	base := hit(now)
	if base <= 0 {
		t.Fatal(base)
	}
	for i := range 2 {
		if err := s.applyFlare(w, now.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	if hit(now.Add(3*time.Second)) != base/2 || hit(now.Add(4*time.Second)) != base {
		t.Fatal("refresh or expiration")
	}
	rows, _ := s.snapshotSkills(now.Add(2 * time.Second))
	s.boosts = nil
	later := now.Add(time.Minute)
	if err := s.resumeSkills(rows, later); err != nil || hit(later) != base/2 || hit(later.Add(2*time.Second)) != base {
		t.Fatal("resume", err, rows)
	}
}

func TestFlareAndLinkCost(t *testing.T) {
	for _, id := range []int32{1159, 1231} {
		w := &attackSkill{id: id, rank: 1, power: 39, reach: 150, escape: 650, hit: 1500, reuse: 2500, initial: 7, cost: 27, magicLevel: 38, element: -1, hate: 288}
		s := spellFixture(t, skillDefinition{ID: id, DisplayID: id, DisplayLevel: 1, MagicKind: "1", Attack: w}, 1)
		now := time.Now()
		s.mp = 33
		castShield(t, s, now)
		if len(s.pending) != 0 || s.mp != 33 {
			t.Fatal("insufficient MP", id)
		}
		s.mp = 34
		castShield(t, s, now)
		castShield(t, s, now)
		if len(s.pending) != 1 || s.mp != 27 {
			t.Fatal("initial MP", id, s.mp)
		}
		for range 2 {
			if len(s.pending) != 1 {
				t.Fatal("missing impact", id)
			}
			h := s.pending[0]
			s.pending = nil
			if !h.launch && id == 1159 {
				stats, _, _ := s.attributes()
				s.health = stats.hp
			}
			if err := s.elementImpact(h, h.at, func(n int) int { return n / 2 }); err != nil {
				t.Fatal(err)
			}
		}
		n := s.visible[29]
		if len(s.pending) != 0 || s.mp != 0 || id == 1159 && n.hp != n.maxHP || id == 1231 && (n.hp >= n.maxHP || s.boosts[id].id != id) {
			t.Fatal("impact", id, n.hp, s.mp)
		}
	}
}
