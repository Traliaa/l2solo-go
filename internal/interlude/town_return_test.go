package interlude

import "testing"

// Sparse regression samples from 0.1.27. Reuse the sampled centre layers
// across a synthetic block, without loading a region file or the game pack.
func TestTownInteriorLayers(t *testing.T) {
	tile := new(region)
	geo := &region{tiles: map[[2]int32]*region{}}
	for _, tc := range []struct {
		id                     int32
		at                     point
		heading, nearest, want int32
		layers                 []int16
	}{
		// Aden warehouse. All nine cells have the same lower floor.
		{30844, point{148155, 26254, -2217}, 0, -2184, -2184, []int16{-1560, -2184}},
		// Giran shop. Only the roof is present in the centre cell.
		{30097, point{79599, 145522, -3494}, 0, -2936, -3494, []int16{-2936}},
		{30080, point{83396, 147904, -3404}, 16384, -3400, -3404, []int16{-3400}},
		// Starter helpers: the authored floor can be under a roof or above another walkable level.
		{30009, point{-71424, 258336, -3104}, 42000, -3104, -3104, []int16{-2544, -3104}},
		{30019, point{-91036, 248044, -3560}, 6000, -3560, -3560, []int16{-2232, -3008, -3560}},
		{30400, point{46112, 41200, -3504}, 17000, -3504, -3504, []int16{-3504}},
		{30131, point{28384, 11056, -4232}, 32000, -4232, -4232, []int16{-2496, -4232}},
		{30575, point{-56736, -113680, -672}, 0, -672, -672, []int16{1960, -672}},
		{30530, point{108567, -173994, -408}, 38000, -408, -408, []int16{-408, -552}},
		// Preserve the two Rune floors and the Heine interior even with a higher surface.
		{31699, point{38384, -48064, -1151}, 49000, -1152, -1151, []int16{896, -1152}},
		{31698, point{38208, -48048, 899}, 0, 896, 899, []int16{1200, 896, -1152}},
		{30894, point{109627, 220168, -3520}, 0, -3216, -3520, []int16{-3216}},
		// Ivory Tower NPCs share XY. Never collapse them onto a single layer.
		{30727, point{85336, 16194, -3664}, 49152, -3672, -3664, []int16{8600, -1248, -1768, -2288, -2800, -3672}},
		{30716, point{85336, 16194, -2799}, 59500, -2800, -2799, []int16{8600, -1248, -1768, -2288, -2800, -3672}},
		{30719, point{85336, 16194, -2285}, 59500, -2288, -2285, []int16{8600, -1248, -1768, -2288, -2800, -3672}},
		{30722, point{85336, 16194, -1769}, 59500, -1768, -1769, []int16{8600, -1248, -1768, -2288, -2800, -3672}},
	} {
		p := tc.at
		geo.tiles[[2]int32{20 + (p.x >> 15), 18 + (p.y >> 15)}] = tile
		tile.data = []byte{2}
		for range 64 {
			tile.data = append(tile.data, byte(len(tc.layers)))
			for _, z := range tc.layers {
				tile.data = cell(tile.data, z, 15)
			}
		}
		if h, ok := geo.nearest(p); !ok || h.z != tc.nearest {
			t.Fatal(tc.id, h, ok)
		}
		bounds := []xy{{p.x - 64, p.y - 64}, {p.x + 64, p.y + 64}}
		town := spawnZone{Shape: "Cuboid", territory: territory{Min: -5000, Max: 0, Nodes: bounds}}
		water := spawnZone{Shape: "Cuboid", territory: territory{Min: 1, Max: 50, Nodes: bounds}}
		n := &npc{id: 42, data: &npcData{ID: tc.id, Type: "Folk"}, point: p, heading: tc.heading}
		n.alignTownFloor(geo, []spawnZone{town}, []spawnZone{water})
		p.z = tc.want
		msg := n.info(nil)
		if n.point != p || msg[0] != 0x16 || readPoint(msg[13:]) != p || int32(le.Uint32(msg[25:])) != tc.heading {
			t.Fatal(tc.id, n.point)
		}
	}
}

func TestIvoryTowerReturnAppearing(t *testing.T) {
	w := &arrivalSink{seen: map[int32]int{}}
	s := &play{inside: true, selected: &character{ObjectID: 1}, game: &Game{}, stream: &stream{Conn: w}}
	s.actor = &participant{}
	s.health = 100
	s.game.npcs = make(cells)
	for id, p := range map[int32]point{30162: {84814, 15886, -4291}, 30727: {85336, 16194, -3664}, 30722: {85336, 16194, -1769}} {
		n := &npc{id: id, data: &npcData{ID: id, Type: "Folk"}, point: p}
		k := cellID(p)
		s.game.npcs[k] = append(s.game.npcs[k], n)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// XML destinations of Verona and Merian. Simulate only the committed
	// position and packet boundary, not the gate menu or its fee transaction.
	for i, at := range []point{{85399, 16197, -3674}, {85399, 16197, -1771}, {84915, 15969, -4289}, {85399, 16197, -3674}} {
		clear(w.seen)
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = at.x, at.y, at.z
		must(s.send(s.teleportPacket(1, at)))
		must(s.syncNPCs())
		if i == 3 {
			s.health = 0
		}
		must(s.process(t.Context(), packet{0x30, 0}))
		must(s.syncNPCs())
		if len(w.seen) != 0 || s.arrival == nil {
			t.Fatal("premature snapshot", i)
		}
		must(s.process(t.Context(), packet{0x30}))
		must(s.syncNPCs())
		must(s.process(t.Context(), packet{0x30}))
		must(s.syncNPCs())
		if s.arrival != nil || w.seen[30727] != 1 || w.seen[30162] != []int{1, 0, 1, 1}[i] || w.seen[30722] != []int{1, 1, 0, 1}[i] {
			t.Fatal(i, w.seen)
		}
		s.target = 30727
		if (s.serviceNPC() != nil) != (i == 0) {
			t.Fatal("wrong floor or dead interaction", i)
		}
	}
}
