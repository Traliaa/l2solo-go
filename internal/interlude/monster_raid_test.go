package interlude

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRaidAndComboWorld(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires private CT0 pack")
	}
	data := map[int32]*npcData{}
	lab := gamePack{npcs: cells{}}
	for _, lo := range []int{18200, 21200, 21400, 25000, 25200, 25300} {
		rows, err := readXMLNPCBatch(filepath.Join(root, "data/stats/npcs", fmt.Sprintf("%05d-%05d.xml", lo, lo+99)))
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range rows {
			switch d.ID {
			case 25038, 25013, 25002, 25209, 21296, 18244, 21408, 25245, 25033, 25303, 25001, 25003, 25039, 25014:
				data[d.ID] = d
				lab.npcs[point{}] = append(lab.npcs[point{}], &npc{data: d})
			}
		}
	}
	if err := lab.loadMonsterDots(root); err != nil {
		t.Fatal(err)
	}
	if len(data) != 14 || len(lab.dots) != 676 {
		t.Fatal(len(data), len(lab.dots))
	}
	now := time.Unix(100000, 0)
	zero := func(int32) int32 { return 0 }
	setup := func(t *testing.T, id int32) (*play, *play, *npc) {
		t.Helper()
		a, b := shieldPair(t, shieldSkill(1040), 210)
		if err := a.updateLife(now); err != nil {
			t.Fatal(err)
		}
		a.health = 100000
		n := &npc{id: 999, data: data[id], point: position(a.selected), hp: 1000}
		n.x += 10
		n.hate = map[*participant]int64{a.actor: 1}
		return a, b, n
	}
	start := func(t *testing.T, a *play, n *npc, id int32) {
		t.Helper()
		choose := func(limit int32) int32 {
			if limit > 1 && limit < 9 {
				for _, list := range n.data.dotSkills {
					for i, w := range list {
						if w.id == id && len(list) == int(limit) {
							return int32(i)
						}
					}
				}
			}
			return 0
		}
		if err := a.respondWithRoll(n, now, choose); err != nil {
			t.Fatal(err)
		}
		if n.magic == nil || n.magic.target != a.actor || n.magic.spell.id != id {
			t.Fatal("cast missing", id)
		}
	}
	t.Run("physical replies", func(t *testing.T) {
		for _, tc := range []struct{ id, skill, hits int32 }{{18244, 4606, 1}, {21296, 4579, 2}} {
			a, _, n := setup(t, tc.id)
			equipTestWeapon(a, itemDef{weaponType: "SWORD", stats: map[string]int32{"pAtk": 100, "pAtkSpd": 325}})
			equipReaction(a, 447, now)
			n.hp, n.maxHP = 100000, 100000
			start(t, a, n, tc.skill)
			v, _, _ := a.attributes()
			want := int32(v.attack*10*70/n.counterSource(now).defence) * tc.hits
			hp := a.health
			if err := a.respondWithRoll(n, n.ready, zero); err != nil {
				t.Fatal(err)
			}
			if want <= 0 || hp <= a.health || n.hp != 100000-want || n.damage[a.actor] != int64(want) {
				t.Fatal(tc, want, hp, a.health, n.hp, n.damage[a.actor])
			}
		}
	})
	t.Run("raid aura versus one", func(t *testing.T) {
		for _, tc := range []struct{ id, skill int32 }{{25038, 4182}, {25013, 4188}, {25002, 4198}, {25209, 4204}} {
			a, b, n := setup(t, tc.id)
			start(t, a, n, tc.skill)
			if n.magic.spell.reuse != 0 || n.magic.spell.levelBonus != 0 {
				t.Fatal("CT0 defaults")
			}
			if tc.skill == 4182 && len(n.magic.targets) != 2 {
				t.Fatal("aura centered on player")
			}
			if tc.skill != 4182 && len(n.magic.targets) != 0 {
				t.Fatal("ONE turned into area")
			}
			if err := a.respondWithRoll(n, n.ready, zero); err != nil {
				t.Fatal(err)
			}
			for _, s := range []*play{a, b} {
				if err := s.updateLife(n.ready); err != nil {
					t.Fatal(err)
				}
			}
			if a.boosts[tc.skill].period != 3330*time.Millisecond || (len(b.boosts) > 0) != (tc.skill == 4182) {
				t.Fatal(tc, a.boosts, b.boosts)
			}
		}
	})
	t.Run("raid short range and escape", func(t *testing.T) {
		a, _, n := setup(t, 25013)
		n.x = a.selected.PosX + 151
		if a.beginMonsterDot(n, now, zero) == nil || n.magic.spell.id != 4192 {
			t.Fatal("short range must fall back to HP drain")
		}
		a, _, n = setup(t, 25013)
		n.x = a.selected.PosX + 151
		checks := 0
		if a.beginMonsterDot(n, now, func(k int32) int32 {
			if k == 100 {
				checks++
				if checks == 2 {
					return 99
				}
			}
			return 0
		}) != nil {
			t.Fatal("AI short range")
		}
		n.x--
		start(t, a, n, 4188)
		a.selected.PosX -= 300
		if err := a.respondWithRoll(n, n.ready, zero); err != nil {
			t.Fatal(err)
		}
		if len(a.boosts) != 0 {
			t.Fatal("escape")
		}
	})
	t.Run("individual reuse", func(t *testing.T) {
		a, _, n := setup(t, 21408)
		start(t, a, n, 4579)
		if err := a.respondWithRoll(n, n.ready, func(k int32) int32 { return k - 1 }); err != nil {
			t.Fatal(err)
		}
		if a.beginMonsterDot(n, n.ready, zero) == nil || n.magic.spell.id != 4036 || len(n.magic.cooldowns) != 2 {
			t.Fatal("long range fallback")
		}
		if len(data[25245].dotSkills[0]) != 3 {
			t.Fatal("lost second raid skill")
		}
		for index, want := range data[25245].dotSkills[0] {
			player, _, boss := setup(t, 25245)
			pick := func(limit int32) int32 {
				if limit == 3 {
					return int32(index)
				}
				return 0
			}
			if player.beginMonsterDot(boss, now, pick) == nil || boss.magic.spell != want {
				t.Fatal("raid skill selection", index)
			}
		}
	})
	for _, tc := range []struct {
		name             string
		id, skill        int32
		reject, hit, dot bool
	}{
		{"blow lands", 21296, 4579, false, true, true},
		{"blow misses but bleed lands", 21296, 4579, true, false, true},
		{"damage and poison", 18244, 4606, false, true, true},
		{"damage despite resistance", 18244, 4606, true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, _, n := setup(t, tc.id)
			start(t, a, n, tc.skill)
			w := n.magic.spell
			if w.power <= 0 || w.reuse != 6000 || w.reach != 40 {
				t.Fatal(w)
			}
			if w.id == 4606 {
				rate := w.monsterChance(n.data, a.game.mods, template{level: 80, men: 60, con: 1})
				if math.Abs(rate-8*1.01) > 1e-8 {
					t.Fatal("MEN", rate)
				}
			}
			hp := a.health
			roll := func(limit int32) int32 {
				if limit == 100 {
					if tc.reject {
						return 99
					}
					return 0
				}
				return limit / 2
			}
			if err := a.respondWithRoll(n, n.ready, roll); err != nil {
				t.Fatal(err)
			}
			if (hp > a.health) != tc.hit || (len(a.boosts) > 0) != tc.dot {
				t.Fatal(hp, a.health, a.boosts)
			}
			if tc.dot {
				rows, _ := a.snapshotSkills(n.ready)
				back := n.ready.Add(24 * time.Hour)
				rejoined := &play{game: a.game}
				rejoined.game.dots = lab.dots
				rejoined.health = 1000
				if err := rejoined.resumeSkills(rows, back); err != nil {
					t.Fatal(err)
				}
				first := back.Add(w.curse.period)
				if rejoined.health != 1000 || rejoined.tickDots(first.Add(-time.Millisecond)) || !rejoined.tickDots(first) {
					t.Fatal("restored damage timing", rejoined.health)
				}
			}
			if tc.hit {
				stats := n.data.Stats
				def, _, _ := a.attributes()
				atk := math.Trunc(stats.Attack.Power) * float64(n.data.Level+89) / 100
				want := 77 * (atk + float64(w.power)) / def.defence
				if w.id == 4606 {
					want = math.Trunc(76 * (atk + float64(w.power)) / def.defence)
				}
				if math.Abs(hp-a.health-want) > 1e-6 {
					t.Fatal(hp-a.health, want)
				}
			}
		})
	}
	t.Run("decrease MP", func(t *testing.T) {
		a, _, n := setup(t, 25013)
		start(t, a, n, 4190)
		if err := a.respondWithRoll(n, n.ready, zero); err != nil {
			t.Fatal(err)
		}
		hp := a.health
		a.setMana(10)
		if a.tickDots(n.ready.Add(3329*time.Millisecond)) || !a.tickDots(n.ready.Add(3330*time.Millisecond)) || a.health != hp || math.Abs(float64(a.mp)+a.mpPart-(10-2*float64(float32(3.33)))) > 1e-6 {
			t.Fatal(a.mp, a.mpPart, a.boosts)
		}
		a.tickDots(n.ready.Add(30 * time.Second))
		if a.mp != 0 || a.mpPart != 0 || a.health != hp {
			t.Fatal("mana clamp")
		}
	})
	for _, test := range []struct {
		id, skill int32
		drain     float64
	}{{25002, 4191, 0}, {25038, 4192, .4}, {25033, 4193, .8}, {25245, 4194, 0}, {25303, 4195, 0}} {
		t.Run(fmt.Sprint(test.skill), func(t *testing.T) {
			a, _, n := setup(t, test.id)
			n.maxHP = 2000
			cls := a.game.classes[0]
			cls.mDef = 100
			a.game.classes[0] = cls
			if test.skill != 4194 {
				n.x += 200
			}
			start(t, a, n, test.skill)
			w := n.magic.spell
			if w.drain != test.drain || w.curse != nil {
				t.Fatal(w)
			}
			a.health = 11
			if err := a.respondWithRoll(n, n.ready, func(k int32) int32 { return k / 2 }); err != nil {
				t.Fatal(err)
			}
			if a.health != 0 || math.Abs(float64(n.hp)+n.fraction-(1000+11*test.drain)) > 1e-6 || len(a.boosts) != 0 {
				t.Fatal(a.health, n.hp, n.fraction)
			}
		})
	}
	for _, tc := range []struct {
		id, skill int32
		group     string
		duration  time.Duration
	}{
		{25038, 4186, "ROOT_MAGICALLY", 30 * time.Second},
		{25001, 4197, "ROOT_MAGICALLY", 30 * time.Second},
		{25003, 4727, "STUN", 9 * time.Second},
		{25039, 4732, "", 0},
		{25014, 4720, "", 0},
	} {
		t.Run(fmt.Sprint(tc.skill), func(t *testing.T) {
			a, b, n := setup(t, tc.id)
			start(t, a, n, tc.skill)
			hp := a.health
			a.move.remaining = []point{{x: 11}}
			a.auto = n
			a.pending = []impact{{spell: &attackSkill{id: 16}}}
			if err := a.respondWithRoll(n, n.ready, zero); err != nil {
				t.Fatal(err)
			}
			if tc.skill == 4197 {
				for _, player := range []*play{a, b} {
					if err := player.updateLife(n.ready); err != nil {
						t.Fatal(err)
					}
				}
				if !b.controlled(n.ready, true) {
					t.Fatal("missing secondary root")
				}
			}
			if tc.group != "ROOT_MAGICALLY" && a.health >= hp {
				t.Fatal("no damage")
			}
			if tc.group == "" {
				if len(a.boosts) != 0 {
					t.Fatal("instant effect persisted")
				}
				return
			}
			h := a.boosts[tc.skill]
			if h.group != tc.group || h.period != 0 || h.until.Sub(n.ready) != tc.duration || !a.controlled(n.ready, true) || a.controlled(h.until, true) || len(a.move.remaining) != 0 {
				t.Fatal("control", h)
			}
			if (len(a.pending) == 0) != (tc.group == "STUN") || (a.auto == nil) != (tc.group == "STUN") {
				t.Fatal("attack/cast interruption")
			}
			if a.nextSegment(n.ready) != nil || a.controlled(n.ready, false) != (tc.group == "STUN") {
				t.Fatal("movement or attack")
			}
		})
	}
	t.Run("control and slow", func(t *testing.T) {
		a, _, _ := setup(t, 25038)
		apply := func(id int32) {
			w := lab.dots[[2]int32{id, 1}]
			if !a.applyModifier(now, w.dotEffect(now)) {
				t.Fatal("apply", id)
			}
			a.controlPackets(w.curse.group)
		}
		apply(4185)
		if !a.controlled(now, false) {
			t.Fatal("sleep")
		}
		a.monsterDamage(1, now, zero)
		if a.controlled(now, false) {
			t.Fatal("damage did not wake")
		}
		apply(4727)
		a.monsterDamage(1, now, func(int32) int32 { return 1 })
		if !a.controlled(now, false) {
			t.Fatal("early stun break")
		}
		a.monsterDamage(1, now, zero)
		if a.controlled(now, false) {
			t.Fatal("stun roll")
		}
		apply(4189)
		a.monsterDamage(1, now, zero)
		if !a.controlled(now, false) {
			t.Fatal("paralysis")
		}
		apply(4187)
		if a.speed() != 108 {
			t.Fatal("slow", a.speed())
		}
		apply(4196)
		if a.speed() != 96 {
			t.Fatal("stacked slow", a.speed())
		}
		apply(4184)
		apply(4183)
		stats, _, _ := a.attributes()
		if stats.pSpeed != 249 || a.boosts[4183].amount != 0.83 {
			t.Fatal("attack debuffs", stats.pSpeed)
		}
	})
	t.Run("lethal impact", func(t *testing.T) {
		a, _, n := setup(t, 18244)
		a.health = 1
		start(t, a, n, 4606)
		if err := a.respondWithRoll(n, n.ready, zero); err != nil {
			t.Fatal(err)
		}
		if a.health != 0 || len(a.boosts) != 0 {
			t.Fatal(a.health, a.boosts)
		}
	})
}

func TestMonsterBlowInterrupt(t *testing.T) {
	now := time.Unix(100, 0)
	a, _ := peerPair(t)
	a.pending = []impact{{spell: &attackSkill{id: 1040}}}
	a.ready = now.Add(200 * time.Millisecond)
	zero := func(int32) int32 { return 0 }
	if a.interruptMonsterBlow(now, 100, template{}, zero) {
		t.Fatal("late interruption")
	}
	a.ready = now.Add(time.Second)
	if !a.interruptMonsterBlow(now, 100, template{}, zero) || len(a.pending) != 0 {
		t.Fatal("pending magic survived")
	}
	a.pending = []impact{{spell: &attackSkill{id: 16}}}
	a.ready = now.Add(time.Second)
	if a.interruptMonsterBlow(now, 100, template{}, zero) {
		t.Fatal("cancelled physical skill")
	}
}

func TestMonsterLaunchBoundary(t *testing.T) {
	n := &npc{data: &npcData{}}
	n.magic = &monsterMagic{spell: &attackSkill{escape: 200}, cast: 550 * time.Millisecond}
	n.data.Radius.Value = 12.9
	s := &play{}
	if !s.monsterLaunchTarget(n, point{}, point{z: 211}) || s.monsterLaunchTarget(n, point{}, point{z: 212}) {
		t.Fatal("strict 3D escape radius")
	}
}

func TestRaidMagicDamage(t *testing.T) {
	for _, tc := range []struct {
		name         string
		crit, resist int32
		want         float64
	}{
		{"ordinary", 10, 98, 91}, {"critical", 9, 98, 273}, {"resist skips crit", 9, 99, 91},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, _ := peerPair(t)
			a.health = 1000
			n := &npc{data: &npcData{Level: 11}, hp: 95, maxHP: 100}
			n.data.Stats.Attack.Magic = 100
			n.magic = &monsterMagic{spell: &attackSkill{id: 4193, power: 10, magicLevel: 11, drain: 0.8}}
			roll := func(limit int32) int32 {
				switch limit {
				case 1000:
					return tc.crit
				case 100:
					return tc.resist
				}
				return limit / 2
			}
			out := a.raidMagicHit(n, template{level: 11, mDef: 100}, time.Unix(100, 0), roll)
			if 1000-a.health != tc.want || n.hp != 100 || n.fraction != 0 || (len(out) == 3) != (tc.resist == 99) {
				t.Fatal(a.health, n.hp, len(out))
			}
		})
	}
}
