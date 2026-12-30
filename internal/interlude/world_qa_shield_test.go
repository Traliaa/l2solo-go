package interlude

import (
	"encoding/xml"
	"testing"
)

func qaShieldLessons(t *testing.T, path int) []skillLearn {
	t.Helper()
	var d skillDefinition
	err := xml.Unmarshal([]byte(`<skill id="153" levels="4">
 <table name="#rShld">1.5 1.7 1.85 2</table>
 <operateType>P</operateType><targetType>SELF</targetType>
 <effects><effect name="Buff"><mul stat="rShld"><value>#rShld</value><using kind="SHIELD"/></mul></effect></effects>
 </skill>`), &d)
	if err != nil {
		t.Fatal(err)
	}
	costs := [3][4]int32{{4700, 12000, 35000, 125000}, {4100, 15000, 30000, 115000}, {4700, 13000, 26000, 94000}}
	var rows []skillLearn
	for i, level := range []int32{20, 28, 40, 52} {
		d.DisplayLevel = int32(i + 1)
		if err := d.resolveBlock(); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, skillLearn{ID: 153, Level: d.DisplayLevel, Required: level, Cost: costs[path][i], NPC: true, Def: d})
	}
	return rows
}

func TestQAContinuingShieldMastery(t *testing.T) {
	for i, path := range qaPaths[:3] {
		t.Run(path.name, func(t *testing.T) {
			s := qaMidHunter(t, path)
			s.game.careers = &careerPack{}
			s.game.teachers = map[int32][]int32{1: {path.first, path.second}}
			rows := qaShieldLessons(t, i)
			for _, class := range []int32{path.first, path.second} {
				tpl := s.game.classes[class]
				tpl.training = rows
				if class == path.first {
					tpl.training = rows[:2]
				}
				s.game.classes[class] = tpl
			}
			shield := held{def: itemDef{kind: 1, slot: 8, stats: map[string]int32{"rShld": 20}}}
			shield.EquippedSlot = 8
			s.bags[1] = bag{shield}
			for j, v := range rows[:3] {
				if j == 2 {
					s.selected.ClassID = path.second
				}
				s.selected.Xp = int64(v.Required-1) * 100
				s.selected.Sp = v.Cost
				if s.nextLesson().ID != 0 {
					t.Fatal("early", v.Level)
				}
				s.selected.Xp = int64(v.Required) * 100
				s.selected.Sp = v.Cost - 1
				if s.nextLesson().ID != 0 {
					t.Fatal("short SP", v.Level)
				}
				s.selected.Sp++
				s.bag()[0].EquippedSlot = -1
				if s.nextLesson().ID != 0 {
					t.Fatal("in bag")
				}
				s.bag()[0].EquippedSlot = 8
				s.bag()[0].def.sigil = true
				if s.nextLesson().ID != 0 {
					t.Fatal("sigil")
				}
				s.bag()[0].def.sigil = false
				got := s.nextLesson()
				if got.ID != 153 || got.Level != v.Level || got.Cost != v.Cost || got.Def.block.value != []float64{1.5, 1.7, 1.85}[j] {
					t.Fatal("shield rank", got.Level, v.Level)
				}
				s.learned = []skillDefinition{got.Def}
			}
			s.selected.Xp, s.selected.Sp = 5000, rows[3].Cost
			if s.nextLesson().ID != 0 {
				t.Fatal("rank four before 52")
			}
			s.learned = nil
			s.qaPilot = false
			if s.nextLesson().ID != 0 {
				t.Fatal("ordinary bot")
			}
			s.qaPilot = true
			if got := s.nextLesson(); got.Level != 1 {
				t.Fatal("missed first lesson", got.Level)
			}
			// Among equally scored passives keep the cheaper inherited rank first.
			resistance := skillLearn{ID: 147, Level: 1, Required: 20, NPC: true, Cost: []int32{2300, 2100, 2300}[i],
				Def: skillDefinition{ID: 147, DisplayLevel: 1, Mode: "P", Bonus: 19}}
			tpl := s.game.classes[path.second]
			tpl.training = append(tpl.training, resistance)
			s.game.classes[path.second] = tpl
			if got := s.nextLesson(); got.ID != 147 {
				t.Fatal("passive priority", got.ID)
			}
			s.learned = []skillDefinition{resistance.Def}
			if got := s.nextLesson(); got.ID != 153 || got.Level != 1 {
				t.Fatal("catch-up", got.ID, got.Level)
			}
		})
	}
}
