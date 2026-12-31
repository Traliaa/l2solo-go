package interlude

import (
	"encoding/xml"
	"testing"
	"time"
)

// CT0 0.1.27 Warsmith.xml and the first twelve rows of skill 260.
func qaHammerLessons(t *testing.T) []skillLearn {
	t.Helper()
	var d skillDefinition
	err := xml.Unmarshal([]byte(`<skill id="260" levels="37">
 <table name="#magic">38 39 40 41 42 43 44 45 46 47 48 49</table>
 <table name="#power">406 432 458 486 515 546 577 610 644 680 717 754</table>
 <table name="#mp">37 38 39 39 40 42 43 44 45 46 48 49</table>
 <table name="#hate">-183 -188 -193 -198 -203 -208 -213 -218 -223 -228 -233 -237</table>
 <operateType>A2</operateType><targetType>ONE</targetType>
 <magicLevel>#magic</magicLevel><power>#power</power><mpConsume>#mp</mpConsume><effectPoint>#hate</effectPoint>
 <hitTime>1080</hitTime><coolTime>720</coolTime><reuseDelay>13000</reuseDelay>
 <castRange>40</castRange><effectRange>400</effectRange>
 <ignoreShld>true</ignoreShld><overHit>true</overHit><nextActionAttack>true</nextActionAttack>
 <abnormalLevel>1</abnormalLevel><abnormalTime>9</abnormalTime><abnormalType>STUN</abnormalType>
 <isDebuff>true</isDebuff><basicProperty>CON</basicProperty><trait>SHOCK</trait>
 <activateRate>50</activateRate><lvlBonusRate>1</lvlBonusRate>
 <conditions><using kind="BLUNT"/></conditions>
 <effects><effect name="PhysicalDamage"/><effect name="Stun"/></effects>
 </skill>`), &d)
	if err != nil {
		t.Fatal(err)
	}
	var rows []skillLearn
	for i := int32(0); i < 12; i++ {
		d.DisplayLevel = i + 1
		w, err := d.resolveAttack(i + 1)
		if err != nil {
			t.Fatal(err)
		}
		if w.activation != 50 || w.trait != "SHOCK" || w.curse == nil || !w.curse.con || w.curse.life != 9*time.Second || w.escape != 400 || !w.follow || !w.overHit {
			t.Fatal("strike", w)
		}
		d.Attack = w
		rows = append(rows, skillLearn{ID: 260, Level: i + 1, Required: 40 + i/3*3, Cost: [...]int32{14000, 15000, 22000, 33000}[i/3], NPC: true, Def: d})
	}
	return rows
}

func TestQAHammerTraining(t *testing.T) {
	s := qaMidHunter(t, qaPaths[4])
	s.selected.ClassID = 57
	s.game.careers = &careerPack{}
	s.game.teachers = map[int32][]int32{1: {57}}
	tpl := s.game.classes[57]
	tpl.training = qaHammerLessons(t)
	s.game.classes[57] = tpl
	var total int32
	for _, lesson := range tpl.training {
		s.selected.Xp = int64(lesson.Required-1) * 100
		s.selected.Sp = lesson.Cost
		equipTestWeapon(s, itemDef{weaponType: "BLUNT"})
		if s.nextLesson().ID != 0 {
			t.Fatal("early", lesson.Level)
		}
		s.selected.Xp += 100
		s.selected.Sp--
		if s.nextLesson().ID != 0 {
			t.Fatal("short SP", lesson.Level)
		}
		s.selected.Sp++
		equipTestWeapon(s, itemDef{weaponType: "SWORD"})
		if s.nextLesson().ID != 0 {
			t.Fatal("wrong weapon")
		}
		equipTestWeapon(s, itemDef{weaponType: "BLUNT"})
		got := s.nextLesson()
		if got.ID != 260 || got.Level != lesson.Level || got.Cost != lesson.Cost || s.selected.Sp != lesson.Cost {
			t.Fatal("rank", lesson.Level, got.ID, got.Level)
		}
		total += got.Cost
		// Model the rank loaded from training after the purchase.
		s.learned = []skillDefinition{got.Def}
		if next := s.nextLesson(); next.ID == 260 && next.Level <= got.Level {
			t.Fatal("duplicate", next.Level)
		}
	}
	if total != 252000 {
		t.Fatal(total)
	}
	s.selected.Xp = 5000
	if s.nextLesson().ID != 0 {
		t.Fatal("extra rank")
	}
	s.learned = nil
	// A cheaper inherited lesson must not take precedence over Hammer Crush.
	old := combatRank(100, 40)
	old.Attack.weapons = []string{"BLUNT"}
	tpl.training = append(tpl.training, skillLearn{ID: 100, Level: 1, Required: 20, NPC: true, Cost: 1200, Def: old})
	s.game.classes[57] = tpl
	if v := s.nextLesson(); v.ID != 260 || v.Level != 1 {
		t.Fatal("priority", v.ID, v.Level)
	}
	s.qaPilot = false
	if s.nextLesson().ID != 0 {
		t.Fatal("non-QA")
	}
}

func TestQAHammerGuards(t *testing.T) {
	s := qaMidHunter(t, qaPaths[4])
	s.selected.ClassID, s.selected.Xp = 57, 4000
	s.learned = []skillDefinition{qaHammerLessons(t)[0].Def}
	equipTestWeapon(s, itemDef{weaponType: "BLUNT"})
	n := &npc{id: 71, data: &npcData{ID: 20228, Level: 28, Type: "Monster"}, hp: 100, maxHP: 100}
	n.data.Reward.XP = 10
	s.visible = map[int32]*npc{71: n}
	now := time.Now()
	s.mp = 62
	check := func(want bool) {
		t.Helper()
		if (s.qaSecondStrike(now, n, s.base()) == 260) != want {
			t.Fatal("unexpected readiness", want)
		}
	}
	check(true)
	s.selected.Xp = 3900
	check(false)
	s.selected.Xp = 4000
	s.boosts = map[int32]herbEffect{1: {group: "SILENCE_PHYSICAL", until: now.Add(time.Second)}}
	check(false)
	s.boosts = nil
	s.mp--
	check(false)
	s.mp++
	s.skillReuse = map[int32]time.Time{260: now.Add(time.Millisecond)}
	check(false)
	now = now.Add(time.Millisecond)
	check(true)
	n.hp = 0
	check(false)
	n.hp = 100
	n.data.Type = "Trainer"
	check(false)
	n.data.Type = "Monster"
	n.raid = &raidParty{}
	check(false)
	n.raid = nil
	delete(s.visible, n.id)
	check(false)
	s.visible[n.id] = n
	s.qaPilot = false
	check(false)
	s.qaPilot = true
	for _, class := range []int32{5, 20, 33, 45, 56} {
		s.selected.ClassID = class
		if qaFirstLesson(class, 260) {
			t.Fatal("unrelated class", class)
		}
		// The fixture only installs the two Dwarf templates.
		tpl := s.game.classes[57]
		tpl.class = class
		s.game.classes[class] = tpl
		check(false)
	}
	s.selected.ClassID = 57
	s.learned[0].DisplayLevel++
	check(false)
	s.learned[0].DisplayLevel--
	s.learned[0].disabled = true
	check(false)
	s.learned[0].disabled = false
	equipTestWeapon(s, itemDef{weaponType: "SWORD"})
	check(false)
}

func qaCombatHunter(t *testing.T, class int32, mode, weapon string, skills ...skillDefinition) (*play, *npc) {
	t.Helper()
	s, n := combatHunter(t, class, 32, skills...)
	t.Setenv("L2SOLO_BARTZ_COMBAT", mode)
	s.qaPilot = true
	tpl := s.game.classes[class]
	s.selected.Xp = 4000
	tpl.curve = &experienceData{Max: 41, ToLevel: make([]int64, 41)}
	tpl.gains = map[int]levelGain{}
	for level := 2; level <= 40; level++ {
		tpl.curve.ToLevel[level] = int64(level) * 100
		tpl.gains[level] = levelGain{Level: level, HP: 100, MP: 100}
	}
	s.game.classes[class] = tpl
	equipTestWeapon(s, bartzTestWeapon(weapon, 40))
	return s, n
}

func TestQAHammerEngagement(t *testing.T) {
	for _, mode := range []string{"0", "1"} {
		t.Run(mode, func(t *testing.T) {
			d := qaHammerLessons(t)[0].Def
			old := combatRank(100, 40)
			old.Attack.weapons = []string{"BLUNT"}
			s, n := qaCombatHunter(t, 57, mode, "BLUNT", old, d)
			expectCombatSkill(t, s, n, 260)
			if s.skillReuse[260].IsZero() || s.mp != 100 || len(s.pending[0].targets) != 1 || s.pending[0].targets[0] != n {
				t.Fatal("reuse or premature MP charge")
			}
		})
	}
}

func TestQAHammerStun(t *testing.T) {
	s := qaMidHunter(t, qaPaths[4])
	w := qaHammerLessons(t)[0].Def.Attack
	now := time.Now()
	for _, tc := range []struct {
		roll               int
		resist, raid, stun bool
	}{
		{0, false, false, true}, {99, false, false, false}, {10, true, false, false}, {0, false, true, false},
	} {
		n := &npc{id: 71, data: &npcData{ID: 20228, Level: 40, Type: "Monster"}, hp: 100, maxHP: 100}
		n.data.Stats.Con = 40
		if tc.resist {
			n.data.SkillList = []npcSkillRef{{ID: 4045, Level: "1"}}
		}
		if tc.raid {
			n.raid = &raidParty{boss: n}
		}
		s.hateImpact(n, w, now, func(int) int { return tc.roll })
		effect, ok := n.curses["STUN"]
		if ok != tc.stun || ok && !effect.until.Equal(now.Add(9*time.Second)) {
			t.Fatal(tc, effect)
		}
	}
}
