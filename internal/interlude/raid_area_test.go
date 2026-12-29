package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRaidAreaWorld(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires private CT0 pack")
	}
	lab := gamePack{npcs: cells{}}
	want := map[int32][]int32{25512: {4171}, 25523: {4172, 4177}, 25524: {4178}, 25286: {4314}, 29056: {4478}, 25244: {4734}, 25158: {4735}, 25305: {4736}, 25063: {4737}, 25365: {4738}, 29054: {4994}, 29065: {5117, 5118}}
	for _, lo := range []int{25000, 25100, 25200, 25300, 25500, 29000} {
		rows, err := readXMLNPCBatch(filepath.Join(root, "data/stats/npcs", fmt.Sprintf("%05d-%05d.xml", lo, lo+99)))
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range rows {
			if want[d.ID] != nil {
				lab.npcs[point{}] = append(lab.npcs[point{}], &npc{data: d})
			}
		}
	}
	if err := lab.loadMonsterDots(root); err != nil {
		t.Fatal(err)
	}
	if len(lab.npcs[point{}]) != len(want) {
		t.Fatal("missing boss")
	}
	for _, src := range lab.npcs[point{}] {
		for _, id := range want[src.data.ID] {
			t.Run(fmt.Sprint(id), func(t *testing.T) {
				var w *attackSkill
				for _, bucket := range src.data.dotSkills {
					for _, spell := range bucket {
						if spell.id == id {
							w = spell
						}
					}
				}
				if src.data.ID == 29065 {
					// NpcData puts Sailren's two holders in parameters, not its AI pool.
					if w != nil {
						t.Fatal("script skill in automatic rotation")
					}
					for _, ref := range src.data.PetSkills {
						if ref.ID == id {
							w = lab.dots[[2]int32{id, ref.Level}]
						}
					}
				}
				if w == nil {
					t.Fatal("missing skill", src.data.ID, id)
				}
				a, b := shieldPair(t, shieldSkill(1040), 40)
				now := time.Now()
				for _, s := range []*play{a, b} {
					s.health = 1000000
					s.applyModifier(now, herbEffect{id: 1040, amount: 1.3, stat: "pDef", until: now.Add(time.Hour)})
				}
				n := &npc{id: 999, data: src.data, point: position(a.selected), hp: 10000}
				zero := func(int32) int32 { return 0 }
				if a.startMonsterCast(n, w, now, n.point, n.point, nil) == nil || len(n.magic.targets) != 2 {
					t.Fatal("targets")
				}
				if (id == 5117 || id == 5118) && (n.magic.cast != time.Duration(w.hit+w.cool)*time.Millisecond || n.magic.ready.Sub(now) != 6*time.Second) {
					t.Fatal("static time")
				}
				a.finishAreaPoison(n, n.ready, zero)
				for _, s := range []*play{a, b} {
					if err := s.updateLife(n.ready); err != nil {
						t.Fatal(err)
					}
					if id == 4177 && len(s.boosts) != 0 {
						t.Fatal("cancel")
					}
					if id != 4177 && id != 5118 && s.health >= 1000000 {
						t.Fatal("no damage", s.health)
					}
					if (id == 4172 || id == 5117) && s.boosts[id].group != "STUN" {
						t.Fatal("no stun")
					}
					if s.health == 0 && s.actor.here.Load() != nil {
						t.Fatal("dead actor still present")
					}
				}
			})
		}
	}
}
func TestRaidAreaCancel(t *testing.T) {
	now := time.Now()
	s := &play{}
	for i := int32(1); i <= 6; i++ {
		s.applyModifier(now.Add(time.Duration(i)), herbEffect{id: i, stealable: true, amount: 1.1, stat: "pDef", until: now.Add(time.Minute)})
	}
	s.applyModifier(now, herbEffect{id: 2280, stat: "pAtk", amount: 1.1, until: now.Add(time.Minute)})
	s.applyModifier(now, herbEffect{id: 4182, group: "POISON", until: now.Add(time.Minute)})
	h := areaImpact{at: now, spell: &attackSkill{id: 5118, magicLevel: 90}}
	s.dispelArea(h, func(int32) int32 { return 25 })
	if len(s.boosts) != 8 {
		t.Fatal("cap")
	}
	s.dispelArea(h, func(int32) int32 { return 0 })
	if len(s.boosts) != 3 || s.boosts[2280].id != 2280 || s.boosts[1].id != 1 || s.boosts[4182].id != 4182 {
		t.Fatal("cancel order")
	}
}
