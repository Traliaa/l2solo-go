package interlude

import (
	"encoding/xml"
	"testing"
	"time"
)

// CT0 0.1.27. The fourth value in #amount is 172 despite the XML comment.
func qaDivineHeal(t *testing.T, rank int32) skillDefinition {
	t.Helper()
	var d skillDefinition
	if err := xml.Unmarshal([]byte(`<skill id="45" levels="9">
 <table name="#amount">143 150 157 172 179 187 203 211 219</table>
 <table name="#effectPoints">204 214 224 245 256 267 289 301 313</table>
 <table name="#magicLevel">26 27 28 30 31 32 34 35 36</table>
 <table name="#mpConsume">60 63 66 70 70 74 79 82 86</table>
 <table name="#mpInitialConsume">15 16 17 18 18 18 20 21 21</table>
 <operateType>A1</operateType><targetType>SELF</targetType>
 <effectPoint>#effectPoints</effectPoint><hitTime>4000</hitTime><isMagic>1</isMagic>
 <magicLevel>#magicLevel</magicLevel><mpConsume>#mpConsume</mpConsume>
 <mpInitialConsume>#mpInitialConsume</mpInitialConsume><reuseDelay>10000</reuseDelay>
 <effects><effect name="Heal"><power>#amount</power></effect></effects></skill>`), &d); err != nil {
		t.Fatal(err)
	}
	d.DisplayLevel = rank
	w, err := d.resolveAttack(rank)
	if err != nil {
		t.Fatal(err)
	}
	d.Attack = w
	return d
}

func TestQADivineHeal(t *testing.T) {
	s := qaMidHunter(t, qaPaths[0])
	s.game.careers = &careerPack{}
	s.game.teachers = map[int32][]int32{30691: {4, 5}}
	now := time.Unix(1, 0)
	for j, amount := range []float64{143, 150, 157, 172, 179, 187, 203, 211, 219} {
		rank := int32(j + 1)
		d := qaDivineHeal(t, rank)
		w := d.Attack
		if !firstCombatSkill(4, 45, rank) || firstCombatSkill(19, 45, rank) || !w.selfOnly() || w.hit != 4000 || w.reuse != 10000 || w.restoration(100, 4) != amount+20 || w.initial+w.cost != []int32{75, 79, 83, 88, 88, 92, 99, 103, 107}[j] {
			t.Fatal(rank, w)
		}
		v := skillLearn{ID: 45, Level: rank, Required: []int32{28, 32, 36}[j/3], Cost: []int32{4000, 8300, 13000}[j/3], NPC: true, Def: d}
		// Rank one with a book is covered by TestQAKnightBookTrip.
		if j > 0 {
			if rank == 7 {
				s.selected.ClassID = 5
			}
			class := s.selected.ClassID
			tpl := s.game.classes[class]
			tpl.training = []skillLearn{v}
			tpl.gains[40] = levelGain{Level: 40, HP: 100, MP: 200}
			tpl.gains[int(v.Required)] = levelGain{HP: 100, MP: 200}
			s.game.classes[class] = tpl
			s.selected.Xp, s.selected.Sp = int64(v.Required)*100, v.Cost
			if class == 5 {
				s.selected.Xp = 4000
			}
			if got := s.nextLesson(); got.ID != 45 || got.Level != rank {
				t.Fatal("missing", class, rank)
			}
		}
		s.learned = []skillDefinition{d}
		tpl := template{skills: s.learned, hp: 100, mp: 200, class: s.selected.ClassID, mSpeed: 333}
		s.health, s.mp = 54, w.initial+w.cost+50
		if s.qaSelfSkill(now, tpl) != 45 {
			t.Fatal("heal", rank)
		}
		s.mp--
		if s.qaSelfSkill(now, tpl) != 0 {
			t.Fatal("reserve")
		}
		s.mp++
		s.skillReuse = map[int32]time.Time{45: now.Add(time.Second)}
		if s.qaSelfSkill(now, tpl) != 0 {
			t.Fatal("reuse")
		}
		now = now.Add(time.Second)
		s.health = 60
		if s.qaSelfSkill(now, tpl) != 0 {
			t.Fatal("healthy")
		}
		tpl.class, s.health = 19, 54
		if s.qaSelfSkill(now, tpl) != 0 {
			t.Fatal("class")
		}
	}
}
