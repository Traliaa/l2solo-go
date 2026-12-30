package interlude

import (
	"encoding/xml"
	"testing"
	"time"
)

// CT0 0.1.27 Destroyer.xml uses the same thresholds and SP for both
// strikes, independently of the Warsmith prices for Hammer Crush.
func qaDestroyerLessons(t *testing.T, id int32) []skillLearn {
	t.Helper()
	var fatal skillDefinition
	if err := xml.Unmarshal([]byte(`<skill id="190" levels="37">
 <table name="#magic">38 39 40 41 42 43 44 45 46 47 48 49</table>
 <table name="#power">615 654 694 737 781 827 875 924 976 1030 1085 1143</table>
 <table name="#mp">40 41 43 43 44 45 47 48 49 51 52 54</table>
 <table name="#hate">-183 -188 -193 -198 -203 -208 -213 -218 -223 -228 -233 -237</table>
 <operateType>A1</operateType><targetType>ONE</targetType>
 <magicLevel>#magic</magicLevel><power>#power</power><mpConsume>#mp</mpConsume><effectPoint>#hate</effectPoint>
 <hitTime>1080</hitTime><coolTime>720</coolTime><reuseDelay>13000</reuseDelay>
 <castRange>40</castRange><effectRange>400</effectRange>
 <ignoreShld>true</ignoreShld><overHit>true</overHit><nextActionAttack>true</nextActionAttack>
 <conditions><using kind="SWORD,BLUNT"/></conditions>
 <effects><effect name="PhysicalDamage"/></effects>
 </skill>`), &fatal); err != nil {
		t.Fatal(err)
	}
	rows := qaHammerLessons(t)
	for i := range rows {
		v := &rows[i]
		v.Cost = [...]int32{11000, 13000, 17000, 27000}[i/3]
		if id == 190 {
			w, err := fatal.resolveAttack(v.Level)
			if err != nil {
				t.Fatal(err)
			}
			fatal.DisplayLevel, fatal.Attack = v.Level, w
			v.Def, v.ID = fatal, 190
		}
	}
	return rows
}

func TestQADestroyerLessons(t *testing.T) {
	for _, id := range []int32{190, 260} {
		s := qaMidHunter(t, qaPaths[3])
		s.game.careers = &careerPack{}
		s.game.teachers = map[int32][]int32{1: {46}}
		s.selected.ClassID = 46
		tpl := s.game.classes[46]
		tpl.training = qaDestroyerLessons(t, id)
		s.game.classes[46] = tpl
		var total int32
		for _, lesson := range tpl.training {
			s.selected.Xp = int64(lesson.Required-1) * 100
			s.selected.Sp = lesson.Cost
			equipTestWeapon(s, itemDef{weaponType: "BLUNT"})
			if s.nextLesson().ID != 0 {
				t.Fatal("early", id, lesson.Level)
			}
			s.selected.Xp += 100
			s.selected.Sp--
			if s.nextLesson().ID != 0 {
				t.Fatal("short SP", id, lesson.Level)
			}
			s.selected.Sp++
			equipTestWeapon(s, itemDef{weaponType: "POLE"})
			if s.nextLesson().ID != 0 {
				t.Fatal("pole", id)
			}
			equipTestWeapon(s, itemDef{weaponType: "SWORD"})
			if (s.nextLesson().ID == id) != (id == 190) {
				t.Fatal("sword", id)
			}
			equipTestWeapon(s, itemDef{weaponType: "BLUNT"})
			got := s.nextLesson()
			if got.ID != id || got.Level != lesson.Level || got.Cost != lesson.Cost || s.selected.Sp != lesson.Cost {
				t.Fatal("rank", id, lesson.Level, got.ID, got.Level)
			}
			total += got.Cost
			s.learned = []skillDefinition{got.Def}
			if next := s.nextLesson(); next.ID == id && next.Level <= got.Level {
				t.Fatal("duplicate", id)
			}
		}
		if total != 204000 {
			t.Fatal(total)
		}
		s.learned = nil
		tpl.training = tpl.training[1:]
		s.game.classes[46] = tpl
		if s.nextLesson().ID != 0 {
			t.Fatal("missing prerequisite", id)
		}
	}
}

func TestQADestroyerSelection(t *testing.T) {
	fatal, hammer := qaDestroyerLessons(t, 190)[0].Def, qaDestroyerLessons(t, 260)[0].Def
	for _, mode := range []string{"0", "1"} {
		for _, tc := range []struct {
			weapon      string
			reuse, want int32
		}{
			{"BLUNT", 0, 260}, {"BLUNT", 260, 190}, {"BLUNT", 190, 260}, {"SWORD", 0, 190},
		} {
			s, n := qaCombatHunter(t, 46, mode, tc.weapon, fatal, hammer)
			if tc.reuse != 0 {
				s.skillReuse = map[int32]time.Time{tc.reuse: time.Now().Add(time.Minute)}
			}
			expectCombatSkill(t, s, n, tc.want)
			if s.skillReuse[tc.want].IsZero() || tc.reuse != 0 && s.skillReuse[tc.reuse].IsZero() {
				t.Fatal("reuse", mode, tc)
			}
		}
	}
}

func TestQADestroyerRefusals(t *testing.T) {
	fatal, hammer := qaDestroyerLessons(t, 190)[0].Def, qaDestroyerLessons(t, 260)[0].Def
	s, n := qaCombatHunter(t, 46, "0", "SWORD", hammer, fatal)
	now := time.Now()
	check := func(want int32) {
		t.Helper()
		if got := s.qaSecondStrike(now, n, s.base()); got != want {
			t.Fatal("strike", got, want)
		}
	}
	s.mp = 64
	check(0)
	s.mp++
	check(190)
	s.skillReuse = map[int32]time.Time{190: now.Add(time.Second)}
	check(0)
	now = now.Add(time.Second)
	check(190)
	s.qaPilot = false
	check(0)
	s.qaPilot = true
	n.hp = 0
	check(0)
	n.hp = 100
	n.raid = &raidParty{boss: n}
	check(0)
	n.raid = nil
	n.data.Type = "Trainer"
	check(0)
	n.data.Type = "Monster"
	equipTestWeapon(s, bartzTestWeapon("DAGGER", 40))
	check(0)
	equipTestWeapon(s, bartzTestWeapon("BLUNT", 40))
	check(260)
	s.skillReuse[190] = now.Add(time.Second)
	s.skillReuse[260] = now.Add(time.Second)
	check(0)
	now = now.Add(time.Second)
	check(260)
	s.mp = 61
	check(0)
}
