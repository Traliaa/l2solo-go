package interlude

import (
	"l2solo/internal/storage"
	"os"
	"testing"
	"time"
)

func TestQACGradeDion(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_STOCK", "0")
	g := qaGateTerrain(t, [2]int32{20, 21}, [2]int32{20, 22})
	if !g.qaRoadOpen(qaDionHome[:]) {
		t.Fatal("closed road")
	}
	for i := 1; i < len(qaDionHome); i++ {
		path := g.segment(qaDionHome[i-1], qaDionHome[i])
		for j := 1; j < 10; j++ {
			from := path[j*len(path)/10]
			to, ok := g.qaMaterialTurn(from, qaDionHome[:])
			if !ok || !g.qaWalkSegment(from, to) {
				t.Fatal("resume", i, j, from)
			}
		}
	}
	s, m, _ := qaRingHunt(t)
	s.selected.Xp = 4100
	s.game.geo = g
	trisha := qaOriginalGate(t, s, 30059, "30059", point{15631, 142885, -2704})
	a := &npc{id: 71, point: point{17296, 114176, -3439}, data: &npcData{ID: 30483, Type: "Folk"}}
	b := &npc{id: 72, point: point{17725, 113906, -11671}, data: &npcData{ID: 30484, Type: "Teleporter"}}
	for _, n := range []*npc{a, b} {
		if err := n.data.loadPages(os.Getenv("QA_CRUMA_DATA")); err != nil || !n.data.cruma {
			t.Fatal(n.id, err)
		}
	}
	target := &npc{id: 74, data: &npcData{Type: "Monster", Level: 41, ID: 20214}, point: point{20545, 116704, -12131}, hp: 100, maxHP: 100}
	target.data.Reward.XP = 1
	m.byID = map[int32][]*npc{20214: {target}, 30059: {trisha}, 30483: {a}, 30484: {b}}
	m.drops[1805] = []int32{20214}
	p := &huntingParty{members: []*play{s}, campus: m}
	s.visible = map[int32]*npc{trisha.id: trisha}
	start := qaDionHome[len(qaDionHome)-1]
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = start.x, start.y, start.z
	qaGateWallet(t, s, 12300)
	db := s.game.db
	if _, e := db.ExecContext(t.Context(), "INSERT INTO interlude_items VALUES (7001,1,7001,1,7,0)"); e != nil {
		t.Fatal(e)
	}
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	resume := func() {
		t.Helper()
		s.target, s.page, s.pageSource = 0, "", nil
		s.qaTravel = qaTravel{}
		s.move = motion{}
		var saved point
		if e := db.QueryRowContext(t.Context(), "SELECT pos_x,pos_y,pos_z FROM interlude_characters WHERE object_id=1 AND owner_name=$1", s.user).Scan(&saved.x, &saved.y, &saved.z); e != nil || saved != position(s.selected) {
			t.Fatal("position not saved", saved, e)
		}
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = saved.x, saved.y, saved.z
		if e := s.loadBags(t.Context()); e != nil {
			t.Fatal(e)
		}
	}
	resume()
	pulse := func(want bool) {
		t.Helper()
		s.writes.at = now
		busy, e := p.qaCrumaPulse(s, now)
		if e != nil || busy != want {
			t.Fatal(position(s.selected), busy, e)
		}
		now = now.Add(time.Second)
	}
	pulse(false) // no Ponti in the world
	s.game.npcs = cells{cellID(b.point): {b}}
	old := s.game.gates[30059][9]
	s.game.gates[30059][9].Fee++
	pulse(false)
	s.game.gates[30059][9] = old
	// A quote made on Tuesday cannot consume the extra 1150 at midnight.
	s.writes.at = now
	quoted := time.Date(2026, 12, 29, 23, 59, 59, 0, time.UTC)
	if busy, e := s.qaMaterialVisit(trisha, 9, quoted); !busy || e != nil || position(s.selected) != start || s.count(57) != 12300 || s.qaTravel.materialQuote != nil {
		t.Fatal("expired QA budget", busy, e)
	}
	pulse(true)
	if distance3(position(s.selected), a.point) > 210 || s.count(57) != 10000 {
		t.Fatal("arrival", position(s.selected), s.count(57))
	}
	resume()
	s.visible = map[int32]*npc{a.id: a}
	pulse(true)
	if distance3(position(s.selected), b.point) > 210 {
		t.Fatal("tower", position(s.selected))
	}
	// Losing the free target cancels the optional hunt. Keep the fare paid.
	target.hp = 0
	s.visible = map[int32]*npc{b.id: b}
	pulse(true)
	if distance3(position(s.selected), crumaOutside) > 90 {
		t.Fatal("outside", position(s.selected))
	}
	s.visible = nil
	for i := 0; distance3(position(s.selected), start) > 180; i++ {
		if i > 40 {
			t.Fatal("return loop", position(s.selected))
		}
		pulse(true)
		if len(s.move.path) == 0 {
			t.Fatal("no movement")
		}
		if i == 12 {
			now = now.Add(time.Duration(float64(time.Second) * float64(len(s.move.path)) / float64(2*s.speed())))
			s.advance(now)
			at := position(s.selected)
			count, e := s.game.q.SaveInterludePosition(t.Context(), storage.SaveInterludePositionParams{ObjectID: 1, OwnerName: s.user, PosX: at.x, PosY: at.y, PosZ: at.z})
			if e != nil || count != 1 {
				t.Fatal(count, e)
			}
			resume()
			continue
		}
		now = now.Add(time.Minute)
		s.advance(now)
	}
	pulse(false)
	if s.count(57) != 10000 || s.count(736) != 0 {
		t.Fatal("unexpected spend")
	}
}
