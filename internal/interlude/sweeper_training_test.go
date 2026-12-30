package interlude

import (
	"slices"
	"testing"
	"time"
)

// CT0 0.1.27 skill trees, cumulative through level 50, including parent ranks.
func checkEquipmentRoutes(t *testing.T, p gamePack) {
	s := play{game: &Game{gamePack: p}}
	for _, tc := range []struct {
		class int32
		ranks int
		sp    int32
	}{
		{0, 8, 10520}, {4, 47, 298620}, {5, 84, 972620},
		{18, 8, 8850}, {19, 47, 303450}, {20, 84, 927450},
		{31, 8, 7850}, {32, 47, 253750}, {33, 84, 738750},
		{44, 8, 11060}, {45, 55, 313760}, {46, 107, 1332760},
		{53, 8, 16120}, {56, 50, 348120}, {57, 98, 1356120},
	} {
		tpl := p.classes[tc.class]
		ranks := map[[2]int32]skillLearn{}
		var cost int32
		sweep := 0
		for _, v := range s.lessons(tpl, nil) {
			if v.Required > 50 || !equipmentMastery(v.ID) && v.ID != 42 {
				continue
			}
			d := v.Def
			if d.ID != v.ID || d.DisplayLevel != v.Level || v.Auto || !v.NPC || len(v.Books) != 0 || v.Cost <= 0 {
				t.Fatal(tc, v.ID, v.Level)
			}
			one := template{class: tc.class, training: []skillLearn{v}}
			offer := func(level, known int32) bool {
				one.level = level
				return len(s.lessons(one, map[int32]int32{v.ID: known})) == 1
			}
			if !offer(v.Required, v.Level-1) || offer(v.Required-1, v.Level-1) || offer(v.Required, v.Level) || v.Level > 1 && offer(v.Required, v.Level-2) {
				t.Fatal("rank gate", tc, v.ID, v.Level)
			}
			if v.ID == 42 {
				sweep++
				w := d.Attack
				if v.Required != 10 || v.Cost != 1100 || v.Level != 1 || w == nil || w.id != 42 || w.rank != 1 || w.cost != 3 || w.hit != 500 || w.reuse != 500 || w.reach != 20 || w.escape != 400 || d.TargetKind != "CORPSE_MOB" {
					t.Fatal("Sweeper", tc, w)
				}
				continue
			}
			if d.Mode != "P" {
				t.Fatal("not passive", tc, d.ID)
			}
			ranks[[2]int32{v.ID, v.Level}] = v
			cost += v.Cost
		}
		for k := range ranks {
			if k[1] > 1 && ranks[[2]int32{k[0], k[1] - 1}].ID == 0 {
				t.Fatal("lost parent rank", tc, k)
			}
		}
		dwarf := tc.class == 53 || tc.class == 56 || tc.class == 57
		if len(ranks) != tc.ranks || cost != tc.sp || sweep > 1 || (sweep == 1) != dwarf || slices.Contains(p.teachers[30527], tc.class) != dwarf {
			t.Fatal(tc, len(ranks), cost, sweep)
		}
	}
}

func TestSweepCastClaim(t *testing.T) {
	w := &attackSkill{id: 42, rank: 1, hit: 500, reuse: 500, cost: 3, reach: 20, escape: 400}
	s := spellFixture(t, skillDefinition{ID: 42, DisplayID: 42, DisplayLevel: 1, Mode: "A1", MagicKind: "2", TargetKind: "CORPSE_MOB", Attack: w}, 1)
	now := time.Now()
	n := s.visible[29]
	n.y = s.selected.PosY + 8
	n.hp = 0
	n.revive = now.Add(time.Minute)
	refuse := func() {
		castShield(t, s, now)
		if len(s.pending) != 0 || s.mp != 500 || !s.skillReuse[42].IsZero() {
			t.Fatal("invalid sweep started")
		}
	}
	refuse()
	n.spoil = &spoilClaim{owner: 99}
	refuse()
	n.spoil.owner = s.actor.id
	n.spoil.busy = true
	refuse()
	n.spoil.busy = false
	n.revive = now.Add(2*time.Second - time.Millisecond)
	refuse()
	n.revive = now.Add(2 * time.Second)
	castShield(t, s, now)
	if len(s.pending) != 1 || s.pending[0].sweepClaim != n.spoil || s.mp != 500 {
		t.Fatal("valid claim rejected")
	}
	dead := &participant{id: 77}
	r := &partyRoster{members: []*participant{s.actor, dead}, cursor: &lootCursor{}}
	s.actor.party.Store(r)
	dead.party.Store(r)
	s.ctx = t.Context()
	for range 2 {
		if err := s.spoilImpact(s.pending[0], s.ready); err != nil {
			t.Fatal(err)
		}
		if s.mp != 500 || n.spoil != s.pending[0].sweepClaim || n.spoil.busy {
			t.Fatal("party refusal charged or discarded claim")
		}
	}
	s.actor.party.Store(nil)
	n.spoil = &spoilClaim{owner: s.actor.id}
	if err := s.spoilImpact(s.pending[0], s.ready); err != nil {
		t.Fatal(err)
	}
	if s.mp != 500 || n.spoil == nil || n.spoil.busy {
		t.Fatal("stale sweep affected new claim")
	}
}
