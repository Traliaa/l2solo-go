package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The CI job extracts only the original XML batches from the reference archive.
func TestLionheartFieldCT0(t *testing.T) {
	root := os.Getenv("QA_CONTROL_DATA")
	if root == "" {
		t.Skip("requires original CT0 skills and NPC data")
	}
	lab := gamePack{npcs: cells{}}
	data := map[int32]*npcData{}
	for _, lo := range []int{20100, 20200, 20600, 20700, 20800, 21000} {
		rows, err := readXMLNPCBatch(filepath.Join(root, "data/stats/npcs", fmt.Sprintf("%05d-%05d.xml", lo, lo+99)))
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range rows {
			data[d.ID] = d
			if d.Type == "Monster" {
				lab.npcs[point{}] = append(lab.npcs[point{}], &npc{data: d})
			}
		}
	}
	if err := lab.loadMonsterDots(root); err != nil {
		t.Fatal(err)
	}
	if len(lab.dots) != 760 {
		t.Fatal("rank count", len(lab.dots))
	}
	for _, tc := range []struct {
		id, skill, rank int32
		trait           string
	}{
		{20136, 4072, 5, "SHOCK"}, {20213, 4073, 4, "SHOCK"}, {20214, 4046, 4, "SLEEP"}, {20219, 4047, 4, "HOLD"}, {20238, 4075, 4, "SHOCK"}, {20660, 4120, 4, "SHOCK"}, {20802, 4118, 4, "PARALYZE"},
	} {
		d := data[tc.id]
		w := lab.dots[[2]int32{tc.skill, tc.rank}]
		if d == nil || w == nil || w.trait != tc.trait || w.curse == nil || w.reuse <= 0 {
			t.Fatal(tc)
		}
		found := false
		for _, bucket := range d.dotSkills {
			for _, spell := range bucket {
				if spell == w {
					found = true
				}
			}
		}
		if !found {
			t.Fatal("missing NPC skill", tc)
		}
	}
	t.Run("FieldSlots", func(t *testing.T) { checkFieldSlots(t, data) })
	t.Run("CrumaCycle", func(t *testing.T) { checkCrumaCycle(t, root, data[20214]) })
	t.Run("Excuro", func(t *testing.T) { checkExcuro(t, data[20214]) })
	shock := lab.dots[[2]int32{4073, 4}]
	if shock.cost != 0 || shock.power != 139 || shock.reuse != 6000 || shock.levelBonus != 1 {
		t.Fatal("Shock", shock)
	}
	sleep := lab.dots[[2]int32{4046, 4}]
	para := lab.dots[[2]int32{4118, 4}]
	if para.initial != 11 || para.cost != 42 || para.area != 200 || para.reach != 300 || para.escape != 800 {
		t.Fatal("Paralysis", para)
	}
	now := time.Now()
	base := template{level: 43, con: 60, wit: 80, men: 30, mDef: 500, mods: &statMods{}}
	boosted := base
	boosted.traits.lion = lionheartSkill(t, 1).Attack.buff(now).spirit.lion
	for _, w := range []*attackSkill{shock, sleep, para} {
		n := &npc{data: data[20802]}
		before := w.monsterChance(n.data, base.mods, base)
		after := w.monsterChance(n.data, base.mods, boosted)
		if before <= after || after <= 0 || before >= 25 {
			t.Fatal(w.id, before, after)
		}
		roll := func(int32) int32 { return int32(before) - 1 }
		if !n.acceptDebuff(w, base, base.mods, now, roll) || n.acceptDebuff(w, boosted, base.mods, now, roll) {
			t.Fatal("resistance", w.id, before, after)
		}
	}
	base.wit = 110
	if sleep.monsterChance(data[20802], base.mods, base) != 0 {
		t.Fatal("sleep must use WIT")
	}
}
