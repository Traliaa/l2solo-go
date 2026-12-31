package interlude

import (
	"l2solo/internal/storage"
	"testing"
	"time"
)

func qaHolyHunter(t *testing.T) (*huntingParty, *play, *npc) {
	t.Helper()
	s := qaMidHunter(t, qaPaths[0])
	s.game.careers = &careerPack{}
	s.game.teachers = map[int32][]int32{30185: {5}}
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	s.game.geo = geo
	s.selected.ClassID, s.selected.Xp, s.selected.Sp = 5, 4000, 12000
	tpl := s.game.classes[5]
	tpl.training = []skillLearn{qaPaladinLesson(t, 1)}
	for i := 40; i <= 50; i++ {
		tpl.gains[i] = levelGain{Level: i, HP: 100, MP: 200}
	}
	s.game.classes[5] = tpl
	s.game.defs[holyBookID] = itemDef{weight: 120, stackable: true}
	s.health = 100
	n := &npc{id: 71, data: qaGolemData(t), point: position(s.selected), hp: 100, maxHP: 100}
	n.x += 140
	master := &npc{id: 72, data: &npcData{ID: 30185, Type: "Trainer"}, point: position(s.selected)}
	m := &courseMap{teachers: map[int32][]*npc{5: {master}}, drops: map[int32][]int32{3053: {20565}}, byID: map[int32][]*npc{20565: {n}}}
	return &huntingParty{members: []*play{s}, campus: m}, s, n
}

func TestQAHolyRoute(t *testing.T) {
	now := time.Unix(100, 0)
	p, s, n := qaHolyHunter(t)
	check := func(want bool) {
		t.Helper()
		trip := p.qaHolyTrip(now)
		if (trip != nil) != want || trip != nil && (trip.target != n || !trip.step.holyBook || trip.step.trial != 0 || !trip.until.After(now)) {
			t.Fatal("target", want)
		}
	}
	check(true)
	if s.nextLesson().ID != 0 || s.count(3053) != 0 {
		t.Fatal("before drop")
	}
	s.qaPilot = false
	check(false)
	s.qaPilot = true
	s.selected.Xp = 3900
	check(false)
	s.selected.Xp = 4900
	check(true)
	s.selected.Xp = 5000
	check(false)
	s.selected.Xp = 4000
	s.selected.ClassID = 4
	check(false)
	s.selected.ClassID = 5
	s.journal[212] = 1
	check(false)
	s.journal[212] = 0
	s.game.defs[3053] = itemDef{weight: 99999, stackable: true}
	check(false)
	s.game.defs[3053] = itemDef{weight: 120, stackable: true}
	p.campus.drops[3053] = nil
	check(false)
	p.campus.drops[3053] = []int32{20565}
	n.hp = 0
	n.revive = now.Add(time.Minute)
	check(false)
	n.hp = 100
	n.revive = time.Time{}
	p.trip = p.qaHolyTrip(now)
	p.qaFinishHolyTrip(now, true)
	check(false)
	now = now.Add(qaInterval)
	check(true)
	// Recreate the session from the three possible committed snapshots.
	for _, stage := range []string{"empty", "book", "trained"} {
		p, s, _ := qaHolyHunter(t)
		switch stage {
		case "book":
			s.bags[1] = append(s.bag(), held{storage.InterludeItem{ItemID: 3053, ObjectID: 3, Quantity: 1, EquippedSlot: -1}, s.game.defs[3053]})
			s.selected.Sp--
			if s.nextLesson().ID != 0 || p.qaHolyTrip(now) != nil {
				t.Fatal("need SP only")
			}
			s.selected.Sp++
		case "trained":
			s.learned = []skillDefinition{qaPaladinLesson(t, 1).Def}
		}
		if (p.qaHolyTrip(now) != nil) != (stage == "empty") || (s.nextLesson().ID == 262) != (stage == "book") {
			t.Fatal(stage)
		}
	}
}

func TestQAHolyPile(t *testing.T) {
	_, s, _ := qaHolyHunter(t)
	s.game.autoLoot = true
	now := time.Unix(100, 0)
	d := &pile{item: 3053, count: 1, owner: s.actor.id, point: position(s.selected), at: now.Add(-time.Second), duration: 5 * time.Minute}
	d.x += 80
	s.seen = map[int32]*pile{77: d}
	check := func(want int32) {
		t.Helper()
		if got := s.qaHolyPile(now); got != want {
			t.Fatal(got, want)
		}
	}
	check(77)
	d.owner++
	check(0)
	d.owner--
	d.raidDrop = true
	check(0)
	d.raidDrop = false
	d.x += 801
	check(0)
	d.x -= 801
	d.at = now
	check(0)
	d.at = now.Add(-d.duration)
	check(0)
	d.at = now.Add(-time.Second)
	d.item = 3056
	check(0)
	d.item = 3053
	other := *d
	s.seen[76] = &other
	check(76)
	s.game.autoLoot = false
	check(0)
	s.game.autoLoot = true
	s.learned = []skillDefinition{qaPaladinLesson(t, 1).Def}
	check(0)
}
