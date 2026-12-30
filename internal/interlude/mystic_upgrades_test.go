package interlude

import (
	"slices"
	"testing"
	"time"
)

func TestMysticUpgradeOwners(t *testing.T) {
	for _, tc := range []struct{ class, child, other, id, first, last int32 }{
		{11, 12, 15, 1181, 1, 3}, {26, 27, 29, 1181, 1, 3}, {39, 40, 42, 1181, 1, 3},
		{11, 12, 39, 1274, 1, 4}, {26, 27, 15, 1274, 1, 4},
		{11, 12, 26, 1220, 1, 8}, {26, 27, 39, 1175, 1, 8}, {39, 40, 11, 1178, 1, 8},
		{11, 12, 15, 1184, 5, 6}, {39, 40, 26, 1147, 3, 6}, {50, 51, 11, 1090, 3, 6},
		{15, 16, 11, 1011, 7, 18}, {42, 43, 39, 1015, 4, 15},
	} {
		for rank := tc.first - 1; rank <= tc.last+1; rank++ {
			v := skillLearn{ID: tc.id, Level: rank, Required: 20}
			want := rank >= tc.first && rank <= tc.last
			if firstCombatSkill(tc.class, tc.id, rank) != want || mysticSpellUpgrade(tc.child, v) != want || mysticSpellUpgrade(tc.other, v) {
				t.Fatal(tc, rank)
			}
		}
	}
}

func checkMysticUpgrades(t *testing.T, p gamePack) {
	t.Helper()
	s := play{game: &Game{gamePack: p}}
	for _, tc := range []struct {
		class, teacher, rows, early, book int32
		prices                            [4]int32
	}{
		{11, 30033, 21, 14, 1372, [4]int32{1400, 2800, 5300, 8800}},
		{15, 30022, 24, 12, 0, [4]int32{1100, 2300, 4400, 7300}},
		{26, 30112, 17, 10, 1370, [4]int32{1600, 3100, 5800, 10000}},
		{29, 30068, 24, 12, 0, [4]int32{1100, 2200, 4100, 6900}},
		{39, 30144, 17, 12, 1371, [4]int32{1600, 2900, 5500, 9300}},
		{42, 30144, 24, 12, 0, [4]int32{1100, 2200, 3900, 7700}},
		{50, 30502, 4, 2, 0, [4]int32{2900, 5800, 11000, 18000}},
	} {
		if !slices.Contains(p.teachers[tc.teacher], tc.class) {
			t.Fatal("teacher", tc)
		}
		seen := map[[2]int32]bool{}
		var early int32
		for _, v := range s.lessons(p.classes[tc.class], nil) {
			if !firstMysticSpell(tc.class, v.ID, v.Level) {
				continue
			}
			idx := (v.Required - 20) / 5
			key := [2]int32{v.ID, v.Level}
			prices, book := tc.prices, tc.book
			if v.ID == 1181 {
				book = 1052
				prices = map[int32][4]int32{
					11: {2900, 5500, 11000}, 26: {3300, 6100, 12000}, 39: {3300, 5800, 11000},
				}[tc.class]
				w := v.Def.Attack
				if idx < 0 || idx >= 3 || v.Level != idx+1 || w.magicLevel != v.Required || w.area != 200 || w.reach != 500 || w.escape != 1000 ||
					w.minTargets != 5 || w.extraTargets != 12 || w.element != 0 || w.elementPower != 20 || w.hit != 4000 || w.reuse != 15000 ||
					w.power != [3]int32{13, 16, 19}[idx] || w.hate != [3]int32{204, 243, 285}[idx] ||
					w.initial != [3]int32{6, 7, 8}[idx] || w.cost != [3]int32{23, 27, 32}[idx] {
					t.Fatal("Flame Strike parameters", tc, key, w)
				}
			}
			if v.ID == 1274 {
				book = 4916
				prices = [4]int32{2900, 5500, 11000, 18000}
				if tc.class == 26 {
					prices = [4]int32{3300, 6100, 12000, 21000}
				}
				if idx < 0 || idx >= 4 || v.Level != idx+1 {
					t.Fatal("Energy Bolt rank", tc, key)
				}
				checkEnergyBolt(t, v.Def, idx)
			}
			if seen[key] || idx < 0 || idx >= 4 || v.Required != 20+5*idx || v.Cost != prices[idx] {
				t.Fatal("price or duplicate", tc, key, v.Required, v.Cost)
			}
			seen[key] = true
			if v.Required <= 25 {
				early++
			}
			one := template{class: tc.class, level: v.Required, training: []skillLearn{v}}
			offers := func(rank int32) int { return len(s.lessons(one, map[int32]int32{v.ID: rank})) }
			if offers(v.Level-1) != 1 || offers(v.Level) != 0 || v.Level > 1 && offers(v.Level-2) != 0 {
				t.Fatal("rank", tc, key)
			}
			if tc.class == 15 && (v.ID == 1011 && v.Level == 7 || v.ID == 1015 && v.Level == 4) {
				a, _ := shieldPair(t, v.Def, 32)
				clickPlayer(t, a, a.actor.id)
				now := time.Now()
				w := v.Def.Attack
				a.regen = now.Add(time.Minute)
				a.health, a.mp = 80, w.initial+w.cost
				castShield(t, a, now)
				if len(a.pending) != 1 || a.mp != w.cost || a.health != 80 {
					t.Fatal("cleric start", key, a.mp, a.health)
				}
				end := a.ready
				tickShield(t, a, end)
				tickShield(t, a, end)
				if a.health != 100 || a.mp != 0 {
					t.Fatal("cleric heal cap or cost", key, a.mp, a.health)
				}
			}
			one.level--
			if offers(v.Level-1) != 0 {
				t.Fatal("early", tc, key)
			}
			if v.Level == 1 {
				if len(v.Books) != 1 || v.Books[0].ID != book || v.Books[0].Count != 1 {
					t.Fatal("first book", tc, key)
				}
				checkOffense(t, &s, v.Def)
				one.level++
				one.training[0].Books = nil
				if offers(0) != 0 {
					t.Fatal("missing book requirement", tc, key)
				}
			} else if len(v.Books) != 0 {
				t.Fatal("extra book", tc, key)
			}
		}
		if int32(len(seen)) != tc.rows || early != tc.early {
			t.Fatal("missing class ranks", tc, len(seen), early)
		}
	}
}

func checkEnergyBolt(t *testing.T, d skillDefinition, i int32) {
	t.Helper()
	w := d.Attack
	if w.element != -1 || w.reach != 400 || w.escape != 900 || w.hit != 2000 || w.reuse != 3000 || w.magicLevel != 20+5*i ||
		w.power != [4]int32{13, 16, 19, 22}[i] || w.hate != [4]int32{102, 122, 143, 166}[i] ||
		w.initial != [4]int32{2, 2, 3, 3}[i] || w.cost != [4]int32{8, 10, 11, 12}[i] {
		t.Fatal("Energy Bolt parameters", w)
	}
	a := spellFixture(t, d, 1)
	now := time.Now()
	a.regen = now.Add(time.Minute)
	a.shots.loaded[2] = 2509
	a.mp = w.initial + w.cost - 1
	castShield(t, a, now)
	if len(a.pending) != 0 || a.mp != w.initial+w.cost-1 || a.shots.loaded[2] != 2509 {
		t.Fatal("Energy Bolt short MP", i)
	}
	a.mp++
	castShield(t, a, now)
	if len(a.pending) != 1 || a.mp != w.cost {
		t.Fatal("Energy Bolt start", i)
	}
	end := a.ready
	if err := a.action(packet{0x37, 0, 0}, now.Add(time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if err := a.tickWithNPCs(end, func(*play, time.Time) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if len(a.pending) != 0 || a.mp != w.cost || a.visible[29].hp != 10000 || a.shots.loaded[2] != 2509 {
		t.Fatal("Energy Bolt cancel", i)
	}
}

func TestFlameStrikeCentre(t *testing.T) {
	w := &attackSkill{id: 1181, rank: 1, power: 13, area: 200, reach: 500, escape: 1000, initial: 6, cost: 23, hit: 4000, reuse: 15000, minTargets: 5, extraTargets: 12}
	a := spellFixture(t, skillDefinition{ID: w.id, DisplayID: w.id, DisplayLevel: 1, MagicKind: "1", Attack: w}, 4)
	now := time.Now()
	centre, edge, outside, private := a.visible[29], a.visible[30], a.visible[31], a.visible[32]
	centre.y += 220
	private.y = centre.y
	edge.y, outside.y = centre.y+200, centre.y-201
	private.dwarfOwner = a.actor.id + 1
	for _, id := range []int32{private.id, centre.id} {
		a.target = id
		centre.castleTower = id == centre.id
		castShield(t, a, now)
		if len(a.pending) != 0 || a.mp != 500 || !a.skillReuse[w.id].IsZero() {
			t.Fatal("invalid centre", id)
		}
	}
	centre.castleTower = false
	castShield(t, a, now)
	if len(a.pending) != 1 || !slices.Equal(a.pending[0].targets, []*npc{centre, edge}) || a.mp != 494 {
		t.Fatal("area around primary", a.mp)
	}
}
