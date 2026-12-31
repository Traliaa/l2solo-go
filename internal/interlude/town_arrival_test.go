package interlude

import (
	"testing"
	"time"
)

// Fixed NPC positions from 0.1.27 *NPCs.xml. Each arrival uses the centre of
// a NORMAL route with the sampled walkable Z plus the CT0 teleport offset.
func TestTownGateReturns(t *testing.T) {
	gates := []struct {
		id             int32
		spawn, arrival point
	}{
		{30134, point{9670, 15537, -4568}, point{9709, 15566, -4563}},       // DarkElfVillage
		{30059, point{15631, 142885, -2704}, point{15671, 142994, -2699}},   // Dion
		{30540, point{115072, -178176, -880}, point{115120, -178224, -891}}, // DwarvenVillage
		{30146, point{46926, 51511, -2976}, point{46890, 51531, -2971}},     // ElvenVillage
		{30320, point{-80752, 149776, -3044}, point{-80749, 149834, -3035}}, // GludinVillage
		{30256, point{-12736, 122816, -3114}, point{-12694, 122776, -3107}}, // Gludio
		{31275, point{147966, -55228, -2728}, point{148024, -55281, -2723}}, // Goddard
		{30233, point{117129, 76917, -2689}, point{117110, 76883, -2691}},   // Hunters
		{30899, point{111386, 219413, -3536}, point{111455, 219400, -3539}}, // Heine
		{30576, point{-45264, -112512, -240}, point{-45186, -112459, -235}}, // OrcVillage
		{30177, point{82992, 53171, -1492}, point{82971, 53207, -1483}},     // Oren
		{31320, point{43824, -47664, -800}, point{43835, -47749, -787}},     // Rune
		{31699, point{38384, -48064, -1151}, point{38316, -48216, -1147}},   // Rune
		{31698, point{38208, -48048, 899}, point{38303, -48040, 901}},       // Rune
		{31964, point{87048, -143448, -1293}, point{87478, -142297, -1324}}, // Schuttgart
		{30006, point{-84108, 244604, -3728}, point{-84141, 244623, -3723}}, // TalkingIsland
	}
	w := &arrivalSink{seen: map[int32]int{}}
	s := &play{inside: true, selected: &character{ObjectID: 1}, game: &Game{}, stream: &stream{Conn: w}}
	s.actor = &participant{}
	s.health = 100
	s.game.npcs = make(cells)
	for _, g := range gates {
		n := &npc{id: g.id, point: g.spawn, data: &npcData{ID: g.id, Type: "Teleporter"}}
		key := cellID(g.spawn)
		s.game.npcs[key] = append(s.game.npcs[key], n)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// Reverse the trip too, including a same-cell reload and Rune's two floors.
	for step := range 2 * len(gates) {
		g := gates[min(step, 2*len(gates)-1-step)]
		clear(w.seen)
		at := g.arrival
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = at.x, at.y, at.z
		s.move = motion{dirty: true, remaining: []point{{1, 2, 3}}}
		s.shieldWalk = &shieldApproach{}
		must(s.send(s.teleportPacket(1, at)))
		must(s.syncNPCs())
		if s.shieldWalk != nil || len(s.move.remaining) != 0 || !s.move.dirty {
			t.Fatal("old route or lost save", g.id)
		}
		must(s.process(t.Context(), packet{1}.ints(at.x+4000, at.y, at.z, at.x, at.y, at.z, 1)))
		must(s.syncNPCs())
		if len(w.seen) != 0 || len(s.visible) != 0 || position(s.selected) != at {
			t.Fatal("premature view", g.id)
		}
		must(s.process(t.Context(), packet{0x30}))
		must(s.syncNPCs())
		must(s.syncNPCs())
		if w.seen[g.id] != 1 || s.visible[g.id] == nil || s.arrival != nil {
			t.Fatal("missing gate", g.id, w.seen)
		}
		for _, other := range gates {
			expected := 0
			if nearCell(cellID(at), cellID(other.spawn)) {
				expected = 1
			}
			if w.seen[other.id] != expected {
				t.Fatal(g.id, other.id, w.seen)
			}
		}
	}
}

func TestTownPendingMovement(t *testing.T) {
	w := new(packetSink)
	s := &play{inside: true, selected: &character{ObjectID: 1, PosX: -12736, PosY: 122816, PosZ: -3114}, game: &Game{}, stream: &stream{Conn: w}}
	s.teleportPacket(1, position(s.selected))
	validate := packet{0x48}.ints(-84108, 244604, -3728, 0, 0)
	send := func(b packet) {
		t.Helper()
		if err := s.process(t.Context(), b); err != nil {
			t.Fatal(err)
		}
	}
	send(validate)
	if w.buf.Len() != 0 {
		t.Fatal("old map position accepted during teleport")
	}
	send(packet{1}.ints(-84108, 244604, -3728, -12736, 122816, -3114, 1))
	if w.buf.Len() != 3 || w.buf.Bytes()[2] != 37 {
		t.Fatal("expected only ActionFailed", w.buf.Bytes())
	}
	w.buf.Reset()
	s.arrival.deadline = time.Now().Add(-time.Second)
	if err := s.syncNPCs(); err != nil {
		t.Fatal(err)
	}
	send(validate)
	if s.arrival != nil || w.buf.Len() < 3 || w.buf.Bytes()[2] != 0x61 {
		t.Fatal("watchdog did not restore position checks")
	}
}
