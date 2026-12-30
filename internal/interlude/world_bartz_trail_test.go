package interlude

import (
	"slices"
	"testing"
	"time"
)

// Five short walls. postFilter keeps the first turn because the second
// is blocked from home. The third is reachable directly, the goal isn't.
func trailMap(t *testing.T, home point) *region {
	t.Helper()
	var data []byte
	for i := range 65536 {
		dx := int32(i/256*8) - (home.x-regionX)/16
		dy := int32(i%256*8) - (home.y-regionY)/16
		if dx < 0 || dx > 39 || dy < -24 || dy > 10 {
			data = le.AppendUint16(append(data, 0), uint16(home.z))
			continue
		}
		data = append(data, 1)
		for j := range 64 {
			x, y := dx+int32(j/8), dy+int32(j%8)
			mask := byte(15)
			if x == 7 && y >= -1 && y <= 1 || x == 38 && y >= -7 && y <= 3 || x == 18 && y >= -13 && y <= -1 ||
				x == 39 && y >= 2 && y <= 10 || x == 17 && y >= -3 && y <= 1 {
				mask = 0
			}
			data = cell(data, int16(home.z), mask)
		}
	}
	g, err := parseRegion(data)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func prepareTrail(t *testing.T, g *Game, home point) []point {
	t.Helper()
	g.geo = trailMap(t, home)
	goal := home
	goal.x += 880
	raw := g.geo.huntPath(home, goal)
	policy := geoPolicy{avoidObstructed: true, pathfinding: true}
	if len(raw) != 4 || g.geo.canMoveToTarget(home, goal, geoPolicy{}) || g.geo.canMoveToTarget(home, raw[1], policy) ||
		!g.geo.canMoveToTarget(home, raw[2], policy) {
		t.Fatal("missing postFilter detour", raw)
	}
	before := slices.Clone(raw)
	short := g.bartzTrail(home, raw)
	if !slices.Equal(raw, before) || !slices.Equal(short, raw[2:]) {
		t.Fatal("unexpected turn selection", raw, short)
	}
	t.Setenv("L2SOLO_BARTZ_TRAIL", "")
	original := g.raidPath(home, goal)
	t.Setenv("L2SOLO_BARTZ_TRAIL", "1")
	path := g.raidPath(home, goal)
	if len(original) != 5 || len(path) != 4 || path[3] != original[4] || !slices.Equal(path, g.raidSteps(home, short)) {
		t.Fatal("expected 5 to 4 CT0 clicks retaining the goal", original, path)
	}
	return path
}

func TestBartzTrailTerrain(t *testing.T) {
	home := point{-71354, 258267, -3104}
	goal := home
	goal.x += 880
	g := &Game{}
	g.server.ID = 1
	prepareTrail(t, g, home)
	raw := g.geo.huntPath(home, goal)
	original := g.raidSteps(home, raw)
	g.server.ID = 2
	if !slices.Equal(g.raidPath(home, goal), original) {
		t.Fatal("other world")
	}
	g.server.ID = 1
	// A narrow patch is crossed only by the otherwise valid shortcut.
	x, y := home.x+90, home.y+27
	g.damageArea = &damageArea{territory: territory{Min: home.z - 5, Max: home.z + 5, Nodes: []xy{
		{x - 3, y - 3}, {x + 3, y - 3}, {x + 3, y + 3}, {x - 3, y + 3},
	}}}
	if g.raidShortcut(home, raw[2]) || !slices.Equal(g.raidPath(home, goal), original) {
		t.Fatal("failed to retain bypass around damage")
	}
	g.damageArea.Nodes = []xy{{home.x - 5, home.y - 5}, {home.x + 5, home.y - 5}, {home.x + 5, home.y + 5}, {home.x - 5, home.y + 5}}
	if len(g.raidPath(home, goal)) != 0 {
		t.Fatal("rescued an invalid original route")
	}
}

func TestBartzTrailWindow(t *testing.T) {
	g := &Game{}
	g.server.ID = 1
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	g.geo = geo
	from := point{spawnX, spawnY, spawnZ}
	var path []point
	for i := int32(1); i <= 16; i++ {
		path = append(path, point{from.x + i*10, from.y, from.z})
	}
	if len(g.bartzTrail(from, nil)) != 0 || !slices.Equal(g.bartzTrail(from, path), []point{path[13], path[15]}) {
		t.Fatal("wrong lookahead")
	}
	end := from
	end.x += 1450
	if !g.raidShortcut(from, end) {
		t.Fatal("rejected 1450")
	}
	t.Setenv("L2SOLO_BARTZ_TRAIL", "")
	direct := g.raidPath(from, end)
	t.Setenv("L2SOLO_BARTZ_TRAIL", "1")
	if len(direct) != 5 || !slices.Equal(g.raidPath(from, end), direct) {
		t.Fatal("changed direct march")
	}
	end.x++
	if g.raidShortcut(from, end) || g.raidShortcut(from, point{from.x + 20, from.y, from.z + 128}) {
		t.Fatal("unsafe shortcut")
	}
}

func checkTrailDeparture(t *testing.T, w *worldTrio, home point, want []point) {
	t.Helper()
	v := w.parties[0].raid.travel
	if v == nil || len(w.members) != 6 {
		t.Fatal("missing joint transit")
	}
	for _, s := range w.members {
		// The first world pulse may already advance the walker. Check the
		// entire remaining segment, including the current position.
		first := w.g.geo.segment(home, want[0])
		advanced := len(first) - len(s.move.path)
		if advanced < 0 || len(s.move.path) == 0 || position(s.selected) != s.move.path[0] ||
			!slices.Equal(s.move.path, first[advanced:]) || v.leg[s] != want[0] || !slices.Equal(v.paths[s], want[1:]) ||
			len(first) > 321 || s.move.path[len(s.move.path)-1] != want[0] {
			t.Fatal("not taking the shortened walk", s.actor.id, v.leg[s], v.paths[s], position(s.selected))
		}
	}
}

func TestBartzTrailPulse(t *testing.T) {
	w, r := raidTravelWorld(t, 2, 1300)
	home := point{-71354, 258267, -3104}
	want := prepareTrail(t, w.g, home)
	r.boss.point = point{home.x + 1300, home.y, home.z}
	r.guards[0].point = r.boss.point
	for _, s := range w.members {
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = home.x, home.y, home.z
		s.publishPeer()
	}
	now := time.Now()
	if err := w.partyTick(now); err != nil {
		t.Fatal(err)
	}
	checkTrailDeparture(t, w, home, want)
	for i := 0; i < 200 && w.parties[0].raid.travel != nil; i++ {
		now = now.Add(100 * time.Millisecond)
		if err := w.partyTick(now); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range w.parties {
		if p.raid.travel != nil || p.raid.boss != r.boss || p.raid.target != r.guards[0] {
			t.Fatal("failed guard handoff")
		}
	}
}
