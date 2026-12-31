package interlude

import (
	"encoding/xml"
	"testing"
	"time"
)

func TestQAShieldStun(t *testing.T) {
	var d skillDefinition
	if err := xml.Unmarshal([]byte(`<skill id="92">
 <operateType>A2</operateType><targetType>ONE</targetType>
 <abnormalLevel>1</abnormalLevel><abnormalTime>9</abnormalTime><abnormalType>STUN</abnormalType>
 <activateRate>80</activateRate><basicProperty>CON</basicProperty><trait>SHOCK</trait>
 <castRange>40</castRange><effectRange>400</effectRange><coolTime>300</coolTime>
 <effectPoint>-189</effectPoint><hitTime>1200</hitTime><isDebuff>true</isDebuff>
 <lvlBonusRate>2</lvlBonusRate><magicLevel>18</magicLevel><mpConsume>11</mpConsume>
 <nextActionAttack>true</nextActionAttack><reuseDelay>12000</reuseDelay>
 <conditions><using kind="SHIELD"/></conditions><effects><effect name="Stun"/></effects></skill>`), &d); err != nil {
		t.Fatal(err)
	}
	d.DisplayLevel = 1
	w, err := d.resolveAttack(1)
	if err != nil || w.dealsPhysicalDamage() || w.cost != 11 || w.reuse != 12000 || !w.follow || w.activation != 80 || w.levelBonus != 2 {
		t.Fatal(w, err)
	}
	d.Attack = w
	if !firstCombatSkill(4, 92, 1) || !firstCombatSkill(4, 92, 15) || firstCombatSkill(4, 92, 16) || firstCombatSkill(19, 92, 1) {
		t.Fatal("class ranks")
	}
	s := qaMidHunter(t, qaPaths[0])
	s.game.careers = &careerPack{}
	s.game.teachers = map[int32][]int32{30691: {4, 5}}
	tpl := s.game.classes[4]
	tpl.training = []skillLearn{{ID: 92, Level: 1, Required: 20, Cost: 1500, NPC: true, Def: d}}
	s.game.classes[4] = tpl
	s.selected.Xp, s.selected.Sp = 2000, 1500
	if s.nextLesson().ID != 0 {
		t.Fatal("without shield")
	}
	equipControl(s, 92)
	s.selected.Sp--
	if s.nextLesson().ID != 0 {
		t.Fatal("short SP")
	}
	s.selected.Sp++
	if s.nextLesson().ID != 92 {
		t.Fatal("lesson")
	}
	s.learned = []skillDefinition{d}
	now := time.Now()
	n := &npc{id: 71, data: &npcData{Type: "Monster", Level: 20, ID: 20228}, hp: 100, maxHP: 100}
	n.data.Reward.XP = 10
	n.data.Stats.Con = 30
	s.visible = map[int32]*npc{n.id: n}
	check := func(want int32) {
		t.Helper()
		if got := s.qaSecondStrike(now, n, s.base()); got != want {
			t.Fatal(got, want)
		}
	}
	s.mp = 35
	check(0)
	s.mp++
	check(92)
	s.skillReuse = map[int32]time.Time{92: now.Add(time.Second)}
	check(0)
	s.skillReuse = nil
	s.bags[s.selected.ObjectID][0].def.sigil = true
	check(0)
	equipControl(s, 92)
	n.hp = 0
	check(0)
	n.hp = 100
	n.curses = map[string]appliedCurse{"STUN": {npcCurse: w.curse, until: now.Add(time.Second)}}
	check(0)
	n.curses = nil
	s.selected.ClassID, s.selected.Xp = 5, 4000
	check(92)
	delete(s.visible, n.id)
	check(0)
	if w.elementChance(n.data, &statMods{}, 0, 1, 1) != 25 {
		t.Fatal("normal target")
	}
	n.data.SkillList = []npcSkillRef{{ID: 4045}}
	if got := w.elementChance(n.data, &statMods{}, 0, 1, 1); got < 8.28 || got > 8.29 {
		t.Fatal("shock resistance", got)
	}
}
