package interlude

import (
	"l2solo/internal/storage"
	"testing"
	"time"
)

func TestQAHolyRecall(t *testing.T) {
	p, s, _ := qaHolyHunter(t)
	now := time.Unix(100, 0)
	tile, err := parseRegion(flatMap(-1512))
	if err != nil {
		t.Fatal(err)
	}
	s.game.geo = &region{tiles: map[[2]int32]*region{{22, 19}: tile}}
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = 84584, 21992, -5288
	m := &s.game.restart
	m.grid = map[xy]string{{22, 18}: "oren_castle_town"}
	dest := point{80304, 56241, -1500}
	m.towns = map[string][]point{"oren_castle_town": {dest}}
	master := p.campus.teachers[5][0]
	master.point = point{79706, 56914, -1510}
	s.bags[1] = append(s.bag(), held{storage.InterludeItem{ItemID: 736, ObjectID: 3, EquippedSlot: -1, Quantity: 1}, itemDef{handler: "ItemSkills", shotSkill: 2013, shotLevel: 1, stackable: true}})
	if p.qaHolyRecall(s, now) {
		t.Fatal("missing book")
	}
	s.bags[1] = append(s.bag(), held{storage.InterludeItem{ItemID: 3053, ObjectID: 4, EquippedSlot: -1, Quantity: 1}, s.game.defs[3053]})
	s.selected.Sp--
	if p.qaHolyRecall(s, now) {
		t.Fatal("missing SP")
	}
	s.selected.Sp++
	p.campus.teachers[5] = nil
	if p.qaHolyRecall(s, now) {
		t.Fatal("missing teacher")
	}
	p.campus.teachers[5] = []*npc{master}
	s.journal[212] = 1
	if p.qaHolyRecall(s, now) {
		t.Fatal("quest")
	}
	s.journal[212] = 0
	if !p.qaHolyRecall(s, now) {
		t.Fatal("Oren")
	}
	if trip := p.chooseCourse(now); trip == nil || trip.step.use != 736 || trip.target != nil {
		t.Fatal("expected UseItem")
	}
	if s.count(736) != 1 || s.count(3053) != 1 || s.selected.Sp != 12000 {
		t.Fatal("planning changed balances")
	}
	s.qaTravel.holyRecall = now.Add(qaInterval)
	if p.qaHolyRecall(s, now) {
		t.Fatal("repeat")
	}
	// The next pulse after an actual arrival uses the ordinary skill menu.
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = dest.x, dest.y, dest.z
	now = now.Add(20 * time.Second)
	if p.qaHolyRecall(s, now) {
		t.Fatal("already in town")
	}
	if trip := p.chooseCourse(now); trip == nil || trip.target != master || trip.step.lesson.ID != 262 || trip.step.lesson.Level != 1 || trip.step.lesson.Cost != 12000 {
		t.Fatal("trainer after arrival")
	}
}
