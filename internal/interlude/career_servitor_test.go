package interlude

import (
	"testing"
	"time"
)

func blessingPet() petView {
	return petView{id: 37, template: &petTemplate{npc: &npcData{Level: 77}, summon: &summonSpec{}, stats: map[string]int32{"org_hp": 100}}}
}
func checkServitorBuff(t *testing.T, s *play, d skillDefinition) {
	t.Helper()
	now := time.Now()
	defer func() { s.pet = petView{}; s.companion = siegeCompanion{}; s.ready = time.Time{} }()
	s.ready = time.Time{}
	before := s.count(3031)
	cast := func() {
		if err := s.action(packet{0x2f}.ints(d.ID, 0).bytes(0), now); err != nil {
			t.Fatal(err)
		}
	}
	cast()
	if len(s.pending) > 0 || s.count(3031) != before {
		t.Fatal("missing servitor")
	}
	s.pet = blessingPet()
	s.pet.pos = position(s.selected)
	s.companion.hp = 50
	cast()
	if len(s.pending) != 1 || before-s.count(3031) != d.Attack.consumeCount {
		t.Fatal("servitor cast", d.ID, before, s.count(3031), len(s.pending))
	}
	for range 2 {
		h := s.pending[0]
		s.pending = nil
		if err := s.elementImpact(h, h.at, nil); err != nil {
			t.Fatal(err)
		}
		now = h.at
	}
	if s.servitorEffect(now) != d.ID {
		t.Fatal("lost blessing", d.ID)
	}
}
func TestServitorBlessings(t *testing.T) {
	now := time.Now()
	s := &play{}
	s.pet = blessingPet()
	s.companion.hp = 50
	s.applyServitor(1346, now)
	x := companionStats{attack: 100, defence: 100, run: 100, speed: 100}
	s.scaleServitor(&x, now)
	if s.companion.hp != 50 || s.servitorMaxHP(now) != 120 || x.run != 90 || x.speed != 120 || x.defence != 120 || int(x.attack) != 110 {
		t.Fatal("warrior", x)
	}
	s.applyServitor(1347, now)
	if s.servitorMaxHP(now) != 100 || s.servitorCasting(now) != 1.2 || s.servitorMagicCritical(now) != 12 {
		t.Fatal("wizard")
	}
	s.applyServitor(1348, now)
	if s.servitorCasting(now) != 1 || s.servitorEvasion(now) != 4 || s.servitorAccuracy(now) != 4 {
		t.Fatal("assassin")
	}
	s.applyServitor(1349, now)
	s.applyServitor(1346, now)
	if s.servitorEffect(now) != 1349 || s.companion.hp != 70 {
		t.Fatal("final")
	}
	s.companion.hp = 120
	if s.expireServitor(now.Add(299*time.Second)) || !s.expireServitor(now.Add(300*time.Second)) || s.companion.hp != 100 {
		t.Fatal("expiry")
	}
	s.pet.template.summon = nil
	s.applyServitor(1349, now)
	if s.companion.blessing.id != 0 {
		t.Fatal("ordinary pet")
	}
}

func TestServitorReplacedDuringCast(t *testing.T) {
	a := spellFixture(t, skillDefinition{}, 1)
	a.pet = blessingPet()
	a.companion.hp = 50
	h := impact{servitorID: a.pet.id - 1, spell: &attackSkill{id: 1349}}
	if err := a.servitorImpact(h, time.Now()); err != nil || a.companion.blessing.id != 0 || a.companion.hp != 50 {
		t.Fatal("replacement inherited pending blessing", err)
	}
}
