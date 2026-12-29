package interlude

import (
	"testing"
	"time"
)

func checkPole(t *testing.T, d skillDefinition) {
	t.Helper()
	w := d.Attack
	cost, power, radius := int32(40), int32(461), int32(150)
	switch d.ID {
	case 48:
		cost, power = 55, 351
	case 452:
		cost, power, radius = 55, 0, 200
	}
	if w == nil || w.area != radius || w.power != power || w.cost != cost || w.overHit != (power > 0) {
		t.Fatal("pole rank", d.ID, w)
	}
	for _, success := range []bool{false, true} {
		a := spellFixture(t, d, 4)
		now := time.Now()
		a.target = 0
		a.shots.loaded[1] = 1835
		use := func() {
			if err := a.action(packet{0x2f}.ints(d.ID, 0).bytes(0), now); err != nil {
				t.Fatal(err)
			}
		}
		equipTestWeapon(a, itemDef{weaponType: "SWORD", stats: map[string]int32{"pAtk": 50, "pAtkSpd": 325}})
		use()
		if len(a.pending) > 0 || a.mp != 500 || a.shots.loaded[1] == 0 {
			t.Fatal("sword permitted", d.ID)
		}
		equipTestWeapon(a, itemDef{weaponType: "POLE", stats: map[string]int32{"pAtk": 50, "pAtkSpd": 325}})
		for i, n := range a.visible {
			n.data.Stats.Defence.Physical = 100
			n.data.Level = w.magicLevel
			n.data.Stats.Int = 30
			n.data.Stats.Con = 30
			n.victim = a.actor
			if i == 32 {
				n.y += radius
			}
		}
		use()
		if len(a.pending) != 1 || len(a.pending[0].targets) != 3 {
			t.Fatal("pole targets", d.ID, len(a.pending))
		}
		a.visible[31].y += radius + 100
		var at time.Time
		for range 2 {
			if len(a.pending) != 1 {
				t.Fatal("launch", d.ID)
			}
			h := a.pending[0]
			a.pending = nil
			at = h.at
			if err := a.elementImpact(h, at, func(limit int) int {
				if limit != 100 {
					return limit / 2
				}
				if success {
					return 0
				}
				return 99
			}); err != nil {
				t.Fatal(err)
			}
		}
		if a.mp != 500-cost || (a.shots.loaded[1] == 0) != (power > 0) {
			t.Fatal("resources", d.ID, a.mp, a.shots)
		}
		for id, n := range a.visible {
			if id >= 31 {
				if n.hp != 10000 || len(n.hate) != 0 || len(n.curses) != 0 || n.victim == nil {
					t.Fatal("outside", id)
				}
				continue
			}
			if (n.hp < 10000) != (power > 0) || n.hp != a.visible[29].hp || n.hate[a.actor] < int64(w.hate) {
				t.Fatal("strike", d.ID, id, n.hp, n.hate)
			}
			if (n.victim == nil) != (success && d.ID != 36) {
				t.Fatal("target", d.ID, id)
			}
			stun := success && d.ID != 36
			if c, ok := n.curses["STUN"]; ok != stun || ok && !c.until.Equal(at.Add(9*time.Second)) {
				t.Fatal("stun", d.ID, id, c)
			}
			n.tickCurses(at.Add(9 * time.Second))
			if len(n.curses) > 0 {
				t.Fatal("expired stun")
			}
		}
	}
}

func TestPoleShockRolls(t *testing.T) {
	w := &attackSkill{id: 452, magicLevel: 55, activation: 50, levelBonus: 1, hate: 203, curse: &npcCurse{group: "STUN", con: true, life: 9 * time.Second}}
	a := spellFixture(t, skillDefinition{}, 1)
	n := a.visible[29]
	n.data.Level = 55
	n.data.Stats.Int = 30
	n.data.Stats.Con = 30
	now := time.Now()
	for _, tc := range []struct {
		resist, raid  bool
		cancel, stun  int
		lost, stunned bool
	}{
		{false, false, 49, 25, true, false},
		{false, false, 50, 24, false, true},
		{true, false, 4, 6, true, false},
		{true, false, 5, 5, false, true},
		{true, false, 5, 6, false, false},
		{false, true, 0, 0, false, false},
	} {
		n.curses = nil
		n.data.SkillList = nil
		if tc.resist {
			n.data.SkillList = []npcSkillRef{{4045, "1"}}
		}
		if tc.raid {
			n.raid = &raidParty{boss: n}
		}
		n.running = true
		n.victim = a.actor
		n.magic = &monsterMagic{target: a.actor, targets: []knownPeer{{}}}
		n.cancelTarget(w, tc.cancel)
		if (n.victim == nil) != tc.lost {
			t.Fatal("cancel", tc)
		}
		a.hateImpact(n, w, now, func(int) int { return tc.stun })
		if _, ok := n.curses["STUN"]; ok != tc.stunned {
			t.Fatal("stun", tc)
		}
		stopped := tc.lost || tc.stunned
		if (n.victim == nil) != stopped || (n.magic.target == nil) != stopped || (len(n.magic.targets) == 0) != stopped || n.running == stopped || n.hate[a.actor] == 0 {
			t.Fatal("interruption", tc)
		}
	}
}

func TestPoleDamage(t *testing.T) {
	a := spellFixture(t, skillDefinition{}, 1)
	n := a.visible[29]
	n.data.Level = 11
	n.data.Stats.Defence.Physical = 76
	n.y = a.selected.PosY
	n.x = a.selected.PosX - 20
	w := &attackSkill{id: 36, power: 461, overHit: true}
	for _, charged := range []bool{false, true} {
		before := n.hp
		draws := []int{20, 0}
		err := a.areaStrike(n, template{attack: 50, spread: 10}, w, time.Now(), charged, func(k int) int {
			if k != 21 || len(draws) == 0 {
				t.Fatal(k)
			}
			v := draws[0]
			draws = draws[1:]
			return v
		})
		want := int32(505)
		if charged {
			want = 555
		}
		if err != nil || len(draws) != 0 || before-n.hp != want {
			t.Fatal(charged, before-n.hp, err)
		}
	}
}

func checkPoleArea(t *testing.T, d skillDefinition) {
	t.Helper()
	w := d.Attack
	a := spellFixture(t, d, 4)
	now := time.Now()
	a.selected.PosX += 256
	a.selected.PosY += 256
	for id, n := range a.visible {
		n.point = position(a.selected)
		n.data.Stats.Defence.Physical = 200
		n.data.Level = 78
		n.data.Stats.Int = 30
		n.victim = a.actor
		switch id {
		case 29:
			n.x += 32
		case 30:
			n.x += 112
		case 31:
			n.x -= 32
		case 32:
			n.x += 151
		}
	}
	use := func() {
		if err := a.action(packet{0x2f}.ints(d.ID, 0).bytes(0), now); err != nil {
			t.Fatal(err)
		}
	}
	equipTestWeapon(a, itemDef{weaponType: "POLE", stats: map[string]int32{"pAtk": 50, "pAtkSpd": 325, "pAtkRange": 80}})
	want, cost, hp := 2, int32(22), 100.
	if d.ID == 347 {
		want, cost, hp = 3, 87, 160
		if w.power != 4040 || w.physicalCrit != 15 || w.element != 3 || w.elementPower != 20 || w.activation != 60 {
			t.Fatal("earthquake data", w)
		}
		a.health = 340
		use()
		if len(a.pending) > 0 || a.mp != 500 || a.health != 340 {
			t.Fatal("lethal cost")
		}
		a.health = 500
	} else if w.power != 90 || w.reach != 40 || w.escape != 400 || !w.follow {
		t.Fatal("sweep data", w)
	}
	use()
	if len(a.pending) != 1 || len(a.pending[0].targets) != want {
		t.Fatal("area", d.ID, a.pending)
	}
	for range 2 {
		if len(a.pending) != 1 {
			t.Fatal("lost launch")
		}
		h := a.pending[0]
		a.pending = nil
		if err := a.elementImpact(h, h.at, func(k int) int { return k / 2 }); err != nil {
			t.Fatal(err)
		}
	}
	if a.mp != 500-cost || a.health != hp {
		t.Fatal("cost", d.ID, a.mp, a.health)
	}
	for id, n := range a.visible {
		hit := id < 29+int32(want)
		if (n.hp < 10000) != hit || (n.victim == nil) != (hit && d.ID == 347) {
			t.Fatal("hit", d.ID, id, n.hp, n.victim == nil)
		}
	}
	if d.ID == 245 && a.auto == nil && a.closingOn == nil && len(a.pending) == 0 {
		t.Fatal("no follow up")
	}
}

func TestWildSweepFrontAndLimit(t *testing.T) {
	a := spellFixture(t, skillDefinition{}, 21)
	a.selected.PosX += 128
	a.selected.PosY += 128
	origin := position(a.selected)
	primary := a.visible[29]
	w := &attackSkill{id: 245, area: 80, minTargets: 5, extraTargets: 12}
	for _, n := range a.visible {
		n.point = origin
		n.x += 32
	}
	pick := func(draw int) []*npc {
		return a.spellTargets(primary, w, time.Now(), func(k int) int {
			if k != 12 {
				t.Fatal("limit", k)
			}
			return draw
		})
	}
	for _, draw := range []int{0, 11} {
		list := pick(draw)
		if len(list) != 5+draw || list[0] != primary {
			t.Fatal("limit includes primary", len(list))
		}
	}
	for _, n := range a.visible {
		if n != primary {
			n.x = origin.x - 1
		}
	}
	a.visible[30].x = origin.x + 32
	// LocationUtil truncates 135 and 225 degrees to 24575 and 40959.
	// Position therefore treats the two diagonals differently.
	a.visible[30].y -= 32
	a.visible[34].x = origin.x + 32
	a.visible[34].y += 32
	a.visible[31].x = origin.x + 32
	a.visible[31].y += 31
	a.visible[32].x = primary.x + 81
	a.visible[33].x = primary.x + 80
	a.selected.Heading = 32768
	list := pick(0)
	if len(list) != 4 || list[0] != primary || a.selected.Heading != 0 {
		t.Fatal("front", len(list), a.selected.Heading)
	}
	for _, n := range list[1:] {
		if n.id != 31 && n.id != 33 && n.id != 34 {
			t.Fatal("unexpected front target", n.id)
		}
	}
}

func TestEarthquakeSTRAndEarth(t *testing.T) {
	a := spellFixture(t, skillDefinition{}, 1)
	n := a.visible[29]
	n.data.Level = 11
	n.data.Stats.Defence.Physical = 76
	n.y = a.selected.PosY
	n.x = a.selected.PosX - 20
	w := &attackSkill{id: 347, power: 4040, element: 3, elementPower: 20, physicalCrit: 15}
	stats := template{attack: 60, mods: &statMods{}, str: 40}
	stats.mods.str[40] = 1.2
	for _, tc := range []struct {
		draw      int
		def, want int32
	}{{179, 20, 8200}, {180, 20, 4100}, {180, 0, 4228}, {180, 40, 3971}} {
		n.hp = 10000
		n.data.elementDefence[3] = tc.def
		err := a.areaStrike(n, stats, w, time.Now(), false, func(k int) int {
			if k == 1000 {
				return tc.draw
			}
			return 0
		})
		if err != nil || 10000-n.hp != tc.want {
			t.Fatal(tc, 10000-n.hp, err)
		}
	}
}
