package interlude

import (
	"encoding/xml"
	"l2solo/internal/storage"
	"testing"
	"time"
)

func qaPaladinLesson(t *testing.T, rank int32) skillLearn {
	t.Helper()
	var d skillDefinition
	if err := xml.Unmarshal([]byte(`<skill id="262" levels="37">
 <table name="#amount">236 245 254 262 271 281 290 299 308 318 327 337</table>
 <table name="#magicLevel">38 39 40 41 42 43 44 45 46 47 48 49</table>
 <table name="#mpConsume">92 95 97 97 101 104 107 111 114 118 121 125</table>
 <table name="#mpConsume_Init">23 24 25 25 26 26 27 28 29 30 31 32</table>
 <operateType>A1</operateType><targetType>ONE</targetType>
 <castRange>600</castRange><effectRange>1100</effectRange><hitTime>5000</hitTime><isMagic>1</isMagic>
 <magicLevel>#magicLevel</magicLevel><mpConsume>#mpConsume</mpConsume><reuseDelay>10000</reuseDelay>
 <effects><effect name="Heal"><power>#amount</power></effect></effects></skill>`), &d); err != nil {
		t.Fatal(err)
	}
	d.DisplayLevel = rank
	w, err := d.resolveAttack(rank)
	if err != nil || w.initial != 0 || w.selfOnly() || w.hit != 5000 || w.reuse != 10000 {
		t.Fatal(rank, w, err)
	}
	d.Attack = w
	var v skillLearn
	if rank == 1 {
		if err := xml.Unmarshal([]byte(`<skill><item id="3053" count="1"/></skill>`), &v); err != nil {
			t.Fatal(err)
		}
	}
	v.ID, v.Level, v.Def, v.NPC = 262, rank, d, true
	v.Required = []int32{40, 43, 46, 49}[(rank-1)/3]
	v.Cost = []int32{12000, 14000, 18000, 27000}[(rank-1)/3]
	return v
}

func TestQAPaladinTraining(t *testing.T) {
	s := qaMidHunter(t, qaPaths[0])
	s.game.careers = &careerPack{}
	s.game.teachers = map[int32][]int32{30691: {5}}
	s.selected.ClassID = 5
	if qaFirstLesson(4, 262) || qaSpellbook(3053) {
		t.Fatal("class or shop")
	}
	for rank := int32(1); rank <= 12; rank++ {
		v := qaPaladinLesson(t, rank)
		tpl := s.game.classes[5]
		tpl.training = []skillLearn{v}
		tpl.gains[int(v.Required)] = levelGain{Level: int(v.Required), HP: 100, MP: 200}
		s.game.classes[5] = tpl
		s.selected.Sp, s.selected.Xp = v.Cost, int64(v.Required)*100-1
		if rank == 1 {
			s.selected.Xp++
			if s.nextLesson().ID != 0 || len(s.qaMissingBooks()) != 0 {
				t.Fatal("without drop")
			}
			s.bags[1] = append(s.bag(), held{storage.InterludeItem{ItemID: 3053, ObjectID: 3, Quantity: 1, EquippedSlot: -1}, itemDef{stackable: true}})
			s.selected.Xp--
		}
		if s.nextLesson().ID != 0 {
			t.Fatal("early", rank)
		}
		s.selected.Xp++
		s.selected.Sp--
		if s.nextLesson().ID != 0 {
			t.Fatal("sp", rank)
		}
		s.selected.Sp++
		if got := s.nextLesson(); got.ID != 262 || got.Level != rank {
			t.Fatal("rank", rank)
		}
		s.bags[1] = s.bag()[:1]
		s.learned = []skillDefinition{v.Def}
		if s.nextLesson().ID != 0 {
			t.Fatal("repeat")
		}
	}
	now := time.Unix(1, 0)
	tpl := template{skills: []skillDefinition{qaDivineHeal(t, 1), s.learned[0]}, class: 5, level: 49, hp: 100, mp: 200, mSpeed: 333}
	s.health, s.mp = 45, 175
	if s.qaSelfSkill(now, tpl) != 262 {
		t.Fatal("prefer Holy Blessing")
	}
	s.mp--
	if s.qaSelfSkill(now, tpl) != 45 {
		t.Fatal("reserve")
	}
	s.mp++
	s.skillReuse = map[int32]time.Time{262: now.Add(time.Second)}
	if s.qaSelfSkill(now, tpl) != 45 {
		t.Fatal("reuse")
	}
}

func TestQAPaladinSelfCast(t *testing.T) {
	for _, mode := range []string{"0", "1"} {
		d := qaPaladinLesson(t, 1).Def
		s, n := qaCombatHunter(t, 5, mode, "SWORD", d)
		tpl := s.game.classes[5]
		tpl.gains[40] = levelGain{Level: 40, HP: 100, MP: 200}
		tpl.mSpeed = 333
		s.game.classes[5] = tpl
		s.target, s.health, s.mp = n.id, 45, 142
		s.visualLevel = s.base().level // Already at this level when the scenario starts.
		now := time.Now()
		if busy, err := s.attackWithSkill(now, n); err != nil || !busy || len(s.pending) != 1 || !s.pending[0].capturedPlayerHeal() || s.pending[0].recipient.actor != nil || s.pending[0].target != nil || s.target != n.id || s.mp != 142 {
			t.Fatal("capture", mode, err)
		}
		s.regen = s.ready.Add(time.Minute)
		tickShield(t, s, s.ready)
		if s.health != 100 || s.mp != 50 || s.target != n.id || len(s.pending) != 0 {
			t.Fatal(mode, s.health, s.mp, s.target)
		}
	}
}
