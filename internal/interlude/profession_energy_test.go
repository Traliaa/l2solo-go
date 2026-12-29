package interlude

import (
	"os"
	"testing"
	"time"
)

func TestEnergyFormula(t *testing.T) {
	stats := template{attack: 50, critAdd: 17, mods: &statMods{}, str: 40}
	stats.mods.str[40] = 1.2
	w := &attackSkill{power: 150, physicalCrit: 15}
	for _, tc := range []struct {
		count    int32
		shot     bool
		draw     float64
		want     int32
		critical bool
	}{
		{1, false, .18, 200, false}, {2, false, .18, 240, false}, {3, true, .18, 560, false}, {4, true, .179, 1297, true}, {7, false, .18, 440, false},
	} {
		got, crit := energyDamage(stats, w, 77, tc.count, tc.shot, tc.draw)
		if got != tc.want || crit != tc.critical {
			t.Fatal(tc, got, crit)
		}
	}
}

func TestEnergyTimer(t *testing.T) {
	var c chargeState
	start := time.Unix(1, 0)
	c.set(2, start)
	c.set(1, start.Add(time.Minute))
	end := start.Add(11 * time.Minute)
	if c.expire(end.Add(-1)) || c.current(end.Add(-1)) != 1 || c.current(end) != 0 || !c.expire(end) || c.expire(end) {
		t.Fatal(c)
	}
}

func checkEnergyTraining(t *testing.T, s *play) {
	t.Helper()
	id := s.selected.ClassID
	focus, maxCharge, hp, weapon := int32(8), int32(7), 25., int32(1299)
	attacks := []int32{7, 9, 6, 5, 261}
	if id != 2 {
		focus, maxCharge, hp, weapon = 50, 7, 20, 253
		attacks = []int32{35, 17, 54, 284}
		if id == 47 {
			maxCharge = 2
			attacks = attacks[2:]
		}
	}
	gear, err := s.game.readItem(os.Getenv("TEST_CT0_0127"), weapon)
	if err != nil {
		t.Fatal(err)
	}
	equip := func() {
		b := s.bag()
		for i := range b {
			if b[i].EquippedSlot == 7 {
				b[i].EquippedSlot = -1
			}
		}
		testWeapon := held{def: gear}
		testWeapon.EquippedSlot = 7
		testWeapon.ItemID = weapon
		s.bags[s.selected.ObjectID] = append(b, testWeapon)
	}
	equip()
	now := time.Now()
	s.health, s.mp = 3000, 2000
	from := position(s.selected)
	s.visible = map[int32]*npc{}
	for i := int32(1); i <= 3; i++ {
		n := &npc{id: i, hp: 100000, maxHP: 100000, point: from, data: &npcData{Type: "Monster", Level: 50}}
		n.data.Stats.Defence.Physical = 200
		n.x += 20 + i
		if i == 3 {
			n.x += 300
		}
		s.visible[i] = n
	}
	s.target = 1
	use := func(skill int32, want bool) {
		t.Helper()
		now = now.Add(time.Minute)
		if err := s.action(packet{0x2f}.ints(skill, 0).bytes(0), now); err != nil {
			t.Fatal(err)
		}
		if (len(s.pending) != 0) != want {
			t.Fatal("cast", id, skill, want, s.energy.level, len(s.pending), gear.weaponType, s.count(5589), s.closingOn != nil)
		}
		if !want {
			return
		}
		stones := s.count(5589)
		if err := s.action(packet{0x2f}.ints(skill, 0).bytes(0), now); err != nil || len(s.pending) != 1 || s.count(5589) != stones {
			t.Fatal("duplicate cast", skill, err)
		}
		for range 2 {
			if len(s.pending) != 1 || s.pending[0].spell == nil || s.pending[0].spell.id != skill {
				t.Fatal("missing impact", skill)
			}
			h := s.pending[0]
			s.pending = nil
			now = h.at
			if err := s.elementImpact(h, now, func(k int) int { return k / 2 }); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.stopAttack(); err != nil {
			t.Fatal(err)
		}
		s.pending = nil
	}
	use(attacks[0], false)
	for index, skill := range attacks {
		for s.energy.level < maxCharge {
			prev, mp, life := s.energy.level, s.mp, s.health
			use(focus, true)
			if s.energy.level != prev+1 || s.mp != mp-5 || s.health != life-hp || le.Uint32(s.penaltyStatus()[1:]) != uint32(prev+1) {
				t.Fatal("charge", id, prev, s.energy, s.mp, s.health)
			}
		}
		use(focus, false)
		if index == 0 && id != 47 {
			// Accept the cast, then move every target beyond its escape distance.
			before, mp, energy := s.count(5589), s.mp, s.energy
			now = now.Add(time.Minute)
			if err := s.action(packet{0x2f}.ints(skill, 0).bytes(0), now); err != nil || len(s.pending) != 1 {
				t.Fatal("cancel setup", err)
			}
			h := s.pending[0]
			s.pending = nil
			for _, n := range s.visible {
				n.x += 2000
			}
			now = h.at
			if err := s.elementImpact(h, now, func(int) int { return 0 }); err != nil {
				t.Fatal(err)
			}
			for _, n := range s.visible {
				n.x -= 2000
			}
			if before-s.count(5589) != before/3 || s.energy != energy || s.mp != mp || len(s.pending) > 0 {
				t.Fatal("escaped targets", id)
			}
			equip()
		}
		before, until := s.count(5589), s.energy.until
		first, second := s.visible[1].hp, s.visible[2].hp
		s.shots.loaded[1] = 1835
		use(skill, true)
		spent := map[int32]int32{5: 3, 6: 2, 261: 4, 54: 1, 284: 2}[skill]
		stones := map[int32]int32{7: 3, 9: 3, 17: 2, 35: 2}[skill]
		if s.energy.level != maxCharge-spent || before-s.count(5589) != stones || s.shots.loaded[1] != 0 || s.visible[1].hp >= first || (s.visible[2].hp < second) != (stones > 0) || s.visible[3].hp != 100000 {
			t.Fatal("energy hit", id, skill, s.energy.level, before, s.count(5589), s.visible[1].hp, s.visible[2].hp)
		}
		if stones > 0 {
			if s.energy.until != until {
				t.Fatal("stone attack refreshed charges")
			}
			equip()
			if s.count(5589) == 0 {
				prev, mp := s.energy, s.mp
				use(skill, false)
				if s.energy != prev || s.mp != mp {
					t.Fatal("paid for missing stones")
				}
			}
		}
	}
}

func TestEnergyMatchEnd(t *testing.T) {
	for _, oly := range []bool{false, true} {
		a, _ := peerPair(t)
		a.seat = &matchSeat{olympiad: oly}
		a.energy.set(5, time.Now())
		if err := a.syncMatch(); err != nil || (a.energy.level == 0) != oly {
			t.Fatal(oly, err, a.energy)
		}
	}
}
func TestEnergyExpiredDuringCast(t *testing.T) {
	a := spellFixture(t, skillDefinition{}, 1)
	n := a.visible[29]
	n.data.Level = 11
	n.data.Stats.Defence.Physical = 77
	w := &attackSkill{id: 6, power: 100, energySpend: 2, energyMin: 2, cost: 28, physicalCrit: 15}
	now := time.Now()
	a.energy.set(4, now.Add(-10*time.Minute))
	stats, _, _ := a.attributes()
	want, _ := energyDamage(stats, w, 77, 2, false, .5)
	if err := a.elementImpact(impact{spell: w, targets: []*npc{n}}, now, func(k int) int { return k / 2 }); err != nil || 10000-n.hp != want || a.mp != 472 || a.energy.current(now) != 0 {
		t.Fatal(err, want, n.hp, a.mp, a.energy)
	}
}
func TestEnergyRequirements(t *testing.T) {
	a := spellFixture(t, skillDefinition{}, 1)
	now := time.Now()
	w := &attackSkill{id: 8, energyMax: 7, hpCost: 25, cost: 5, weapons: []string{"DUAL"}}
	equipTestWeapon(a, itemDef{weaponType: "DUALFIST"})
	if a.canUsePhysical(now, w) {
		t.Fatal("wrong weapon")
	}
	equipTestWeapon(a, itemDef{weaponType: "DUAL"})
	a.health = 25
	if a.canUsePhysical(now, w) {
		t.Fatal("lethal cost")
	}
	a.health = 26
	if !a.canUsePhysical(now, w) {
		t.Fatal("valid focus")
	}
	a.mp = 4
	if a.canUsePhysical(now, w) {
		t.Fatal("insufficient MP")
	}
	a.mp = 5
	a.energy.set(7, now)
	if a.canUsePhysical(now, w) || !a.canUsePhysical(now.Add(10*time.Minute), w) {
		t.Fatal("maximum charge")
	}
}
