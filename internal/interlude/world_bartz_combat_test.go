package interlude

import (
	"testing"
	"time"
)

func combatRank(id, reach int32) skillDefinition {
	w := &attackSkill{id: id, rank: 1, cost: 8, initial: 2, hit: 900, reuse: 1800, power: 12, reach: reach, escape: 1100}
	kind := "1"
	if w.physical() {
		w.initial, w.cost, kind = 0, 10, ""
		w.weapons = []string{"BOW"}
		if id == 3 {
			w.weapons = []string{"SWORD"}
		}
	}
	return skillDefinition{ID: id, DisplayLevel: 1, MagicKind: kind, Attack: w}
}

func combatHunter(t *testing.T, class, distance int32, skills ...skillDefinition) (*play, *npc) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_COMBAT", "1")
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	s, n := responseFighter(t, geo, point{spawnX + distance, spawnY, spawnZ})
	base := s.game.classes[0]
	base.class, base.mp, base.mSpeed, base.mAtk = class, 100, 333, 30
	base.radius = [2]float64{}
	s.game.classes[class] = base
	s.selected.ClassID, s.selected.PosX = class, spawnX
	s.learned, s.mp = skills, 100
	s.publishPeer()
	return s, n
}

func expectCombatSkill(t *testing.T, s *play, n *npc, want int32) {
	t.Helper()
	if err := s.engageMob(n, time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(s.pending) != 1 || s.pending[0].spell == nil || s.pending[0].spell.id != want || s.target != n.id {
		t.Fatalf("want skill %d, target=%d, pending=%v, closing=%v", want, s.target, s.pending, s.closingOn != nil)
	}
}

func TestBartzCombatMagePriority(t *testing.T) {
	for _, mode := range []string{"off", "main", "drain", "close", "unlearned"} {
		t.Run(mode, func(t *testing.T) {
			s, n := combatHunter(t, 11, 80, combatRank(1177, 600), combatRank(1172, 150), combatRank(1234, 600), combatRank(1230, 900))
			want := int32(1230)
			switch mode {
			case "off":
				t.Setenv("L2SOLO_BARTZ_COMBAT", "")
				want = 1177
			case "drain":
				s.health, want = 54, 1234
			case "close":
				n.provoke(s.actor)
				want = 1172
			case "unlearned":
				s.learned, want = s.learned[:1], 1177
			}
			expectCombatSkill(t, s, n, want)
		})
	}
}

func TestBartzCombatFinisher(t *testing.T) {
	for _, hp := range []int32{9, 10} {
		s, n := combatHunter(t, 0, 32, combatRank(3, 40))
		equipTestWeapon(s, bartzTestWeapon("SWORD", 40))
		n.hp = hp
		if hp == 10 {
			expectCombatSkill(t, s, n, 3)
		} else if err := s.engageMob(n, time.Now()); err != nil || len(s.pending) != 1 || s.pending[0].spell != nil || s.auto != n || s.mp != 100 {
			t.Fatal("expected ordinary finishing strike", err)
		}
	}
}

func TestBartzCombatSupportReserve(t *testing.T) {
	for _, tc := range []struct {
		class, mana int32
		group, cast bool
	}{{97, 64, true, false}, {16, 65, true, true}, {15, 64, true, false}, {43, 64, true, false}, {17, 64, true, false},
		{16, 21, false, true}, {12, 21, true, true}, {12, 20, true, false}} {
		s, n := combatHunter(t, tc.class, 32, combatRank(1177, 600))
		s.mp = tc.mana
		if tc.group {
			s.actor.party.Store(&partyRoster{members: []*participant{s.actor, {id: 98}}})
		}
		used, err := s.attackWithSkill(time.Now(), n)
		s.actor.party.Store(nil)
		if err != nil || used != tc.cast {
			t.Fatal("post-cast MP reserve", tc, err, used)
		}
	}
}

func TestBartzCombatArcher(t *testing.T) {
	for _, mode := range []string{"priority", "distance", "arrows", "low target", "low MP", "reuse", "bow recovery", "outside"} {
		t.Run(mode, func(t *testing.T) {
			s, n := combatHunter(t, 9, 500, combatRank(56, 650), combatRank(101, 600), combatRank(19, 500))
			bow := bartzTestWeapon("BOW", 50)
			bow.grade, bow.stats["pAtkRange"] = "D", 500
			equipTestWeapon(s, bow)
			var arrows held
			arrows.EquippedSlot, arrows.Quantity = 8, 10
			arrows.def.arrow, arrows.def.grade = true, "D"
			s.bags[s.selected.ObjectID] = append(s.bag(), arrows)
			n.hp, s.mp = 35, 41
			now := time.Now()
			want := int32(0)
			switch mode {
			case "priority":
				want = 19
			case "distance":
				n.x++
				want = 101
			case "arrows":
				s.bag()[1].def.grade = "A"
			case "low target":
				n.hp = 34
			case "low MP":
				s.mp = 40
			case "reuse":
				s.skillReuse = map[int32]time.Time{19: now.Add(time.Minute), 101: now.Add(time.Minute)}
				want = 56
			case "bow recovery":
				s.bowReady = now.Add(time.Second)
			case "outside":
				n.x += 200
			}
			if want != 0 {
				expectCombatSkill(t, s, n, want)
			} else if used, err := s.attackWithSkill(now, n); used || err != nil || len(s.pending) != 0 || s.closingOn != nil {
				t.Fatal("expected handoff to normal bow attack", err)
			}
		})
	}
}

func TestBartzCombatFallback(t *testing.T) {
	for _, mode := range []string{"mana", "range", "cooldown", "disabled", "reagent", "area", "approach"} {
		t.Run(mode, func(t *testing.T) {
			s, n := combatHunter(t, 12, 500, combatRank(1230, 600), combatRank(1177, 800))
			w := s.learned[0].Attack
			switch mode {
			case "mana":
				w.cost = 89
			case "range":
				w.reach = 480
			case "cooldown":
				s.skillReuse = map[int32]time.Time{1230: time.Now().Add(time.Minute)}
			case "disabled":
				s.learned[0].disabled = true
			case "reagent":
				w.consumeID, w.consumeCount = 2508, 1
			case "area":
				w.area = 100
			case "approach":
				n.x += 500
				if err := s.engageMob(n, time.Now()); err != nil || s.closingOn != n || s.closingSpell == nil || s.closingSpell.id != 1177 || len(s.move.path) == 0 || s.mp != 100 {
					t.Fatal("expected approach for longest available spell", err)
				}
				return
			}
			expectCombatSkill(t, s, n, 1177)
		})
	}
}
