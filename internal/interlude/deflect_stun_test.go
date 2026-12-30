package interlude

import (
	"testing"
	"time"
)

func TestDeflectAndStunAccess(t *testing.T) {
	g := &Game{}
	g.careers = &careerPack{}
	s := &play{game: g}
	for _, tc := range []struct {
		class, id, rank, level, known int32
		ok                            bool
	}{
		{4, 112, 1, 23, 0, false}, {4, 112, 1, 24, 0, true}, {19, 112, 2, 32, 1, true}, {32, 112, 2, 32, 0, false},
		{32, 112, 2, 32, 2, false}, {4, 112, 3, 49, 2, false}, {45, 112, 1, 36, 0, false},
		{45, 100, 1, 19, 0, false}, {56, 100, 1, 20, 0, true}, {45, 100, 15, 36, 14, true}, {56, 100, 16, 50, 15, false},
		{50, 100, 12, 35, 11, true}, {50, 100, 13, 40, 12, false}, {4, 100, 1, 36, 0, false}, {53, 100, 1, 36, 0, false}, {56, 100, 1, 20, 1, false},
	} {
		required := int32(20) + 4*((tc.rank-1)/3)
		if tc.class == 50 {
			required = 20 + 5*((tc.rank-1)/3)
		}
		if tc.id == 112 {
			required = 16 + 8*tc.rank
		}
		v := skillLearn{ID: tc.id, Level: tc.rank, Required: required, NPC: true, Cost: 1,
			Def: skillDefinition{ID: tc.id, DisplayLevel: tc.rank, Attack: &attackSkill{id: tc.id, rank: tc.rank}}}
		tpl := template{class: tc.class, level: tc.level, training: []skillLearn{v}}
		if got := len(s.lessons(tpl, map[int32]int32{tc.id: tc.known})); (got == 1) != tc.ok {
			t.Fatalf("%+v offers %d", tc, got)
		}
	}
}

func TestDeflectArrowAndStunShield(t *testing.T) {
	a, _ := peerPair(t)
	now := time.Now()
	v := &peerView{defence: 76, heading: 32768, point: point{x: 50}, bowDeflect: float64(float32(1.4))}
	stats := template{attack: 50}
	damage := func(id int32) int32 {
		dmg, _ := a.matchDamage(now, stats, v, &attackSkill{id: id, power: 50}, pvpPhysical, 1, 1, func(int32) int32 { return 0 })
		return dmg
	}
	if damage(56) != 60 || damage(100) != 100 {
		t.Fatal("bow-only defence", damage(56), damage(100))
	}
	v.bowGuard = true
	if damage(56) != 5 {
		t.Fatal("combined bow traits", damage(56))
	}
	v.blockAngle, v.blockRate, v.blockDef = 360, 100, 76
	if damage(100) != 50 || damage(255) != 50 || damage(260) != 100 {
		t.Fatal("Stun Attack must allow shield defence", damage(100), damage(260))
	}
}

func checkDeflectAndStun(t *testing.T, p gamePack) {
	s := &play{game: &Game{gamePack: p}}
	for _, tc := range []struct {
		class, id int32
		prices    []int32
	}{
		{4, 112, []int32{10000, 25000}}, {19, 112, []int32{8800, 25000}}, {32, 112, []int32{8800, 22000}},
		{5, 112, []int32{10000, 25000, 42000, 82000}}, {20, 112, []int32{8800, 25000, 35000, 82000}}, {33, 112, []int32{8800, 22000, 29000, 58000}},
		{1, 100, []int32{1200, 2100, 4000, 6100, 10000}}, {54, 100, []int32{1400, 2600, 4400, 8300, 11000}}, {50, 100, []int32{960, 1900, 3500, 5900}},
		{45, 100, []int32{1100, 1800, 3600, 5600, 8600}}, {56, 100, []int32{1200, 2300, 4400, 8300, 11000}},
		{46, 100, []int32{1100, 1800, 3600, 5600, 8600}}, {57, 100, []int32{1200, 2300, 4400, 8300, 11000}},
	} {
		tpl := p.classes[tc.class]
		ranks := len(tc.prices)
		if tc.id == 100 {
			ranks *= 3
		}
		seen := make(map[int32]bool)
		for _, v := range s.lessons(tpl, nil) {
			if v.ID != tc.id {
				continue
			}
			i := int(v.Level) - 1
			if i < 0 || i >= ranks || seen[v.Level] || len(v.Books) != 0 {
				t.Fatalf("class %d invalid %d/%d", tc.class, v.ID, v.Level)
			}
			seen[v.Level] = true
			w := v.Def.Attack
			if v.ID == 112 {
				if v.Required != [4]int32{24, 32, 43, 49}[i] || v.Cost != tc.prices[i] || w.cost != [4]int32{11, 14, 19, 22}[i] || w.hit != 1500 || w.reuse != 10000 || w.modifier == nil {
					t.Fatalf("Deflect Arrow %d/%d", tc.class, v.Level)
				}
				h := w.buff(time.Time{})
				target := template{boosts: map[int32]herbEffect{112: h}}
				if h.stat != "bowDefence" || h.priority != v.Level || h.until.Sub(time.Time{}) != 20*time.Minute || target.weaponFactor("BOW") != 2-float64(float32(116+i*8)/100) || target.weaponFactor("BLUNT") != 1 {
					t.Fatal("wrong Deflect Arrow effect", v.Level)
				}
				if tc.class == 5 {
					checkDeflectStunRefusal(t, v.Def)
					checkFighterSelf(t, v.Def)
				}
			} else {
				step := 4
				if tc.class == 50 {
					step = 5
				}
				if v.Required != int32(20+step*(i/3)) || v.Cost != tc.prices[i/3] || w.cost != [15]int32{20, 21, 21, 22, 23, 23, 25, 26, 27, 29, 29, 30, 32, 33, 34}[i] || w.power != [15]int32{30, 33, 35, 41, 44, 48, 55, 59, 64, 73, 79, 84, 96, 102, 109}[i] {
					t.Fatalf("Stun Attack %d/%d", tc.class, v.Level)
				}
				if len(w.weapons) != 1 || w.weapons[0] != "BLUNT" || w.curse == nil || w.curse.life != 9*time.Second || w.activation != 50 || w.trait != "SHOCK" || w.reach != 40 || w.escape != 400 || w.hit != 1080 || w.cool != 720 || w.reuse != 13000 || !w.follow || !w.overHit {
					t.Fatal("wrong Stun Attack effect", v.Level)
				}
				if tc.class == 56 && v.Level == 15 {
					checkDeflectStunRefusal(t, v.Def)
					checkStrike(t, v.Def)
				}
			}
		}
		if len(seen) != ranks {
			t.Fatalf("class %d missing %d ranks, got %v", tc.class, tc.id, seen)
		}
	}
}

func checkDeflectStunRefusal(t *testing.T, d skillDefinition) {
	t.Helper()
	a := spellFixture(t, d, 1)
	now := time.Now()
	w := d.Attack
	refuse := func() {
		t.Helper()
		before, reuse := a.mp, a.skillReuse[w.id]
		castShield(t, a, now)
		if len(a.pending) != 0 || a.mp != before || a.skillReuse[w.id] != reuse || a.boosts[w.id].id != 0 {
			t.Fatal("refusal changed cast state", w.id)
		}
	}
	if w.id == 100 {
		equipTestWeapon(a, itemDef{weaponType: "SWORD", stats: map[string]int32{"pAtk": 50, "pAtkSpd": 325}})
		refuse()
		equipTestWeapon(a, itemDef{weaponType: "BLUNT", stats: map[string]int32{"pAtk": 50, "pAtkSpd": 325}})
	}
	a.mp = w.cost - 1
	refuse()
	a.mp = w.cost
	a.startReuse(w.id, w.rank, now, 10000)
	refuse()
}
