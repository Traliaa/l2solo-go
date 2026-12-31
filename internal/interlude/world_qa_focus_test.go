package interlude

import (
	"encoding/xml"
	"math"
	"testing"
)

func TestQAFocusMind(t *testing.T) {
	const raw = `<skill id="191" levels="6"><table name="#regMp">1.1 1.5 1.9 2.3 2.7 3.1</table>
 <operateType>P</operateType><targetType>SELF</targetType>
 <effects><effect name="Buff"><add stat="regMp">#regMp</add></effect></effects></skill>`
	var data struct {
		Effects []passiveNode `xml:"effects>effect"`
	}
	if err := xml.Unmarshal([]byte(raw), &data); err != nil {
		t.Fatal(err)
	}
	for i, costs := range [3][3]int32{{39000, 42000, 82000}, {39000, 35000, 82000}, {28000, 29000, 58000}} {
		path := qaPaths[i]
		s := qaMidHunter(t, path)
		s.game.careers = &careerPack{}
		s.game.teachers = map[int32][]int32{30360: {path.first, path.second}}
		for j, req := range []int32{36, 43, 49} {
			rank := int32(j + 1)
			var d skillDefinition
			if err := xml.Unmarshal([]byte(raw), &d); err != nil {
				t.Fatal(err)
			}
			d.DisplayLevel = rank
			if err := d.bindPassive(data.Effects[0].Children); err != nil {
				t.Fatal(err)
			}
			if j > 0 {
				s.selected.ClassID = path.second
			}
			class := s.selected.ClassID
			tpl := s.game.classes[class]
			tpl.training = []skillLearn{{ID: 191, Level: rank, NPC: true, Required: req, Cost: costs[j], Def: d}}
			s.game.classes[class] = tpl
			s.selected.Xp, s.selected.Sp = int64(req)*100-1, costs[j]
			if s.nextLesson().ID != 0 {
				t.Fatal("level", class, rank)
			}
			s.selected.Xp++
			s.selected.Sp--
			if s.nextLesson().ID != 0 {
				t.Fatal("SP", class, rank)
			}
			s.selected.Sp++
			if j > 0 {
				prev := s.learned
				s.learned = nil
				if s.nextLesson().ID != 0 {
					t.Fatal("skipped rank", class, rank)
				}
				s.learned = prev
			}
			if got := s.nextLesson(); got.ID != 191 || got.Level != rank || got.Cost != costs[j] {
				t.Fatal("missing", class, rank)
			}
			s.learned = []skillDefinition{d}
			if s.nextLesson().ID != 0 {
				t.Fatal("repeat", class, rank)
			}
			bonus := []float64{1.1, 1.5, 1.9}[j]
			if d.passive[0].value != bonus {
				t.Fatal(d.passive)
			}
			tpl.pass.mpRegen = d.passive[0].value
			tpl.mpFactor, tpl.setRegen = 1.2, 1.518
			for _, movement := range []float64{1.5, 1.1, 1, .7} {
				s.setMana(0)
				for k := 0; k < 6; k++ {
					s.setMana(float64(s.mp) + s.mpPart + tpl.manaRegen(.5, 1.3, movement))
				}
				if got, want := float64(s.mp)+s.mpPart, (1.3*1.2+bonus+1.518)*movement*6; math.Abs(got-want) > 1e-8 {
					t.Fatal(class, rank, got, want)
				}
			}
		}
	}
	if qaFirstLesson(46, 191) || qaFirstLesson(57, 191) {
		t.Fatal("wrong class")
	}
}
