package interlude

import (
	"testing"
	"time"
)

func TestCounterTurnsBeforeNextArrow(t *testing.T) {
	geo, err := parseRegion(flatMap(0))
	if err != nil {
		t.Fatal(err)
	}
	mods := &statMods{}
	cls := template{hp: 100, pDef: 1000, mods: mods}
	n := &npc{id: 2, hp: 100, maxHP: 100, respawn: time.Second, point: point{regionX + 104, regionY + 104, 0}, data: &npcData{Type: "Monster", Level: 11}}
	n.data.Stats.Attack.Speed = 300
	n.data.Stats.Attack.Reach = 40
	n.data.Stats.Defence.Physical = 76
	s := testFighter(gamePack{geo: geo, mods: mods, classes: roster{0: cls}}, 0, n)
	defer s.leave()
	s.selected.PosX -= 32
	equipTestWeapon(s, itemDef{bow: true})
	now := time.Unix(100, 0)
	fire := func() {
		t.Helper()
		if err := s.strike(now, n, template{attack: 40, pSpeed: 500}, func(int32) int32 { return 0 }); err != nil {
			t.Fatal(err)
		}
	}
	fire()
	// Even a miss turns the defender. The previous arrow retains its damage.
	if msg, _ := s.counterWithRoll(n, now, func(int32) int32 { return 999 }); len(msg) < 14 || msg[13] != 128 {
		t.Fatal("expected missed counter")
	}
	now = now.Add(time.Second)
	fire()
	if len(s.pending) != 2 || s.pending[0].damage != 48 || s.pending[1].damage != 40 {
		t.Fatal(s.pending)
	}
	if got := le.Uint32(n.info(mods)[25:]); got != 32767 {
		t.Fatal("observer heading", got)
	}
	n.health(now, 100)
	n.health(now.Add(time.Second), 0)
	if _, mult := (hitBonus{}).condition(position(s.selected), n, false); mult != 1.2 {
		t.Fatal("stale facing on respawn")
	}
}

func TestCombatHeadingSectors(t *testing.T) {
	for _, tc := range []struct {
		x, y, heading int32
		mult          float64
	}{
		{1, 0, 0, 1.2}, {1, 1, 8191, 1.2}, {0, 1, 16383, 1.1}, {-1, 1, 24575, 1.1}, {-1, 0, 32767, 1}, {-1, -1, 40959, 1}, {0, -1, 49151, 1.1}, {1, -1, 57343, 1.1},
	} {
		n := &npc{point: point{x: tc.x, y: tc.y}}
		if got := combatHeading(point{}, n.point); got != tc.heading {
			t.Fatal(tc, got)
		}
		if _, mult := (hitBonus{}).condition(point{}, n, false); mult != tc.mult {
			t.Fatal(tc, mult)
		}
	}
}

func TestPlayerAttackFacing(t *testing.T) {
	geo, err := parseRegion(flatMap(0))
	if err != nil {
		t.Fatal(err)
	}
	mods := &statMods{}
	cls := template{hp: 100, pDef: 1000, mods: mods, reach: 40, pSpeed: 500}
	for _, tc := range []struct {
		name     string
		distance int32
		bow      bool
		want     int32
	}{
		{"out of range", 64, false, 0}, {"miss", 32, false, 32767}, {"no arrows", 32, true, 32767},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := &npc{id: 2, hp: 100, maxHP: 100, point: point{regionX + 104, regionY + 104, 0}, data: &npcData{Type: "Monster", Level: 1}}
			n.data.Stats.Attack.Speed = 300
			n.data.Stats.Attack.Reach = 80
			s := testFighter(gamePack{geo: geo, mods: mods, classes: roster{0: cls}}, 0, n)
			defer s.leave()
			s.selected.PosX += tc.distance
			if tc.bow {
				equipTestWeapon(s, itemDef{bow: true})
			}
			now := time.Unix(100, 0)
			if err := s.beginWithRoll(now, n, cls, 0, nil, func(int32) int32 { return 999 }); err != nil {
				t.Fatal(err)
			}
			if s.selected.Heading != tc.want {
				t.Fatalf("heading %d, want %d", s.selected.Heading, tc.want)
			}
			s.publishPeer()
			if v := s.actor.view.Load(); v == nil || v.heading != tc.want {
				t.Fatal("stale peer heading")
			}
			if tc.bow || tc.distance > cls.reach {
				if len(s.pending) != 0 || !s.ready.IsZero() || !s.bowReady.IsZero() {
					t.Fatal("rejected attack queued")
				}
				return
			}
			if len(s.pending) != 1 || s.pending[0].flags&128 == 0 {
				t.Fatal("expected miss")
			}
			// 801 misses from the front but hits from behind with this bonus.
			s.game.bonus = hitBonus{Back: bonusValue{10}}
			msg, _ := s.counterWithRoll(n, now, func(int32) int32 { return 801 })
			if len(msg) < 14 || msg[13] != 128 {
				t.Fatal("counter used stale heading")
			}
		})
	}
}

func TestPlayerSkillFacing(t *testing.T) {
	now := time.Unix(100, 0)
	for _, tc := range []struct {
		name  string
		skill attackSkill
	}{
		{"power strike", attackSkill{id: 3, weapons: []string{"SWORD"}}},
		{"wind strike", attackSkill{id: 1177, magicLevel: 1, power: 10}},
		{"weakness", attackSkill{id: 1164, modifier: &attackModifier{}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, _ := shieldPair(t, shieldSkill(1040), 32)
			n := &npc{id: 29, hp: 100, point: position(a.selected), data: &npcData{Type: "Monster", Level: 1}}
			n.y += 32
			n.data.Stats.Defence.Magic = 50
			equipTestWeapon(a, itemDef{weaponType: "SWORD"})
			w := tc.skill
			w.cost, w.hit, w.reach = 5, 1000, 100
			stats := template{mSpeed: 333, pSpeed: 333, mods: &statMods{}, magic: 30}
			a.selected.Heading = 1234
			for _, mp := range []int32{0, 80} {
				a.mp = mp
				if err := a.begin(now, n, stats, 1, &w); err != nil {
					t.Fatal(err)
				}
				if mp == 0 {
					if a.selected.Heading != 1234 || len(a.pending) != 0 {
						t.Fatal("rejected skill turned player")
					}
				} else if a.selected.Heading != 16383 || len(a.pending) != 1 {
					t.Fatal("skill facing", a.selected.Heading, len(a.pending))
				}
			}
		})
	}
	for _, self := range []bool{false, true} {
		a, _ := shieldPair(t, shieldSkill(1040), 32)
		a.selected.Heading = 32767
		want := int32(0)
		if self {
			a.target = a.selected.ObjectID
			want = 32767
		}
		castShield(t, a, now)
		if len(a.pending) != 1 || a.selected.Heading != want {
			t.Fatal("shield", self, a.selected.Heading, len(a.pending))
		}
	}
}
