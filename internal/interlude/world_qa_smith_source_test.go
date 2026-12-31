package interlude

import (
	"testing"
	"time"
)

func TestQACGradeSources(t *testing.T) {
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(100, 0)
	for _, tc := range []struct {
		grade      string
		level, mob int32
	}{{"D", 21, 20507}, {"C", 41, 20214}} {
		s, r := qaSmithShot(t, tc.grade)
		s.selected.Name = qaPaths[4].name
		if tc.grade == "D" {
			s.selected.ClassID = 56
		}
		s.selected.Xp = int64(tc.level) * 100
		s.game.geo = geo
		n := &npc{id: 71, data: &npcData{Type: "Monster", Level: tc.level, ID: tc.mob}, point: position(s.selected), hp: 100, maxHP: 100}
		n.data.Reward.XP = 1
		n.x += 120
		m := &courseMap{drops: map[int32][]int32{r.Scroll: {tc.mob}}}
		p := &huntingParty{members: []*play{s}, campus: m}
		s.visible = map[int32]*npc{n.id: n}
		check := func(want bool) {
			t.Helper()
			id := p.qaSmithMaterial()
			if got := s.qaSmithSource(m, n, id, now); got != want {
				t.Fatal(tc.grade, id, got, want)
			}
		}
		check(false)
		s.bags[1] = append(s.bag()[:1], s.bag()[2:]...)
		check(true)
		n.z -= 5000
		check(false)
		n.z += 5000
		n.data.Level -= 4
		check(false)
		n.data.Level += 6
		check(false)
		n.data.Level = tc.level
		n.x += 800
		check(false)
		n.x -= 800
		delete(s.visible, n.id)
		check(false)
		s.visible[n.id] = n
		delete(m.drops, r.Scroll)
		check(false)
		m.drops[r.Scroll] = []int32{tc.mob}
		p.trip = &courseTrip{}
		check(false)
		p.trip = nil
		s.qaTravel.recentFields[0] = qaFailedField{when: now, at: n.location()}
		check(false)
		s.qaTravel.recentFields[0] = qaFailedField{}
		check(true)
		s.botBook = []int32{r.ID}
		check(false)
	}
}
