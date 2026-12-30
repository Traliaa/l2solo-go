package interlude

import (
	"testing"
	"time"
)

func bartzFieldsFixture(t *testing.T) (*huntingParty, func(id, level, offset int32) *npc) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_FIELDS", "1")
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	start := point{spawnX, spawnY, spawnZ}
	s, _ := responseFighter(t, geo, start)
	s.game.server.ID = 1
	p := &huntingParty{members: []*play{s}, campus: &courseMap{grounds: map[int32][]*npc{}}, home: start, origin: start, claims: huntClaims{}}
	return p, func(id, level, offset int32) *npc {
		n := &npc{id: id, data: &npcData{Type: "Monster", Level: level, ID: 20000 + id}, point: point{start.x + offset, start.y, start.z}, hp: 100, maxHP: 100}
		n.data.Reward.XP = 10
		n.data.Stats.Defence.Physical = 50
		p.campus.grounds[level] = append(p.campus.grounds[level], n)
		return n
	}
}

func TestBartzFieldsSelection(t *testing.T) {
	p, spawn := bartzFieldsFixture(t)
	now := time.Now()
	near := spawn(1, 1, 80)
	far := spawn(2, 1, 1500)
	spawn(3, 1, 1540)
	spawn(4, 1, 1580)
	t.Setenv("L2SOLO_BARTZ_FIELDS", "")
	p.chooseField(now)
	if p.home != p.origin {
		t.Fatal("stock search lost existing home")
	}
	t.Setenv("L2SOLO_BARTZ_FIELDS", "1")
	p.chooseField(now.Add(time.Second))
	if p.home != p.origin {
		t.Fatal("bypassed current evaluation interval")
	}
	p.chooseField(now.Add(time.Minute))
	if p.home != far.point || !p.fieldFound {
		t.Fatal("live cluster lost to sparse field", p.home)
	}
	for _, n := range p.campus.grounds[1][1:] {
		n.hp = 0
		n.revive = now.Add(10 * time.Minute)
		p.members[0].visible[n.id] = n
	}
	p.members[0].selected.PosX = far.x
	if !p.depleted(now.Add(time.Minute)) {
		t.Fatal("long respawns did not trigger a move")
	}
	p.nextField = now
	p.chooseField(now.Add(time.Minute + time.Second))
	if p.home != near.point {
		t.Fatal("stranded in a depleted camp", p.home)
	}
}

func TestBartzFieldsBand(t *testing.T) {
	p, spawn := bartzFieldsFixture(t)
	now := time.Now()
	spawn(1, 20, 50)
	best := spawn(2, 21, 1000)
	spawn(3, 22, 10)
	if !p.chooseBartzField(now, 20, 24, false, false) || p.home != best.point {
		t.Fatal("party intersection", p.home)
	}
	if p.chooseBartzField(now, 20, 25, false, false) {
		t.Fatal("empty level intersection")
	}
	if p.chooseBartzField(now, 17, 17, false, false) {
		t.Fatal("ignored weakest member")
	}
}

func TestBartzFieldsSupply(t *testing.T) {
	g := bartzFieldGrid{}
	g.add(point{x: -1}, false)
	g.add(point{x: 549}, false)
	g.add(point{x: 550}, false)
	g.add(point{x: 999}, false)
	g.add(point{x: 1000}, false)
	g.add(point{x: 20, z: 191}, false)
	if got := g.supply(point{x: -1}); got != 6 {
		t.Fatal("density across sector edge", got)
	}
	g.add(point{x: 2}, true)
	if got := g.supply(point{x: -1}); got != 4 {
		t.Fatal("crowded sector", got)
	}
}

func TestBartzFieldsCostAndStability(t *testing.T) {
	p, spawn := bartzFieldsFixture(t)
	now := time.Now()
	a, b := spawn(2, 1, 1200), spawn(1, 1, -1200)
	pick := func(known bool, want *npc) {
		t.Helper()
		if !p.chooseBartzField(now, 1, 1, known, false) || p.home != want.point {
			t.Fatalf("expected %d, got %v", want.id, p.home)
		}
	}
	pick(false, b)
	p.campus.grounds[1] = []*npc{b, a}
	pick(false, b)
	a.data.Reward.XP = 40
	pick(true, b)
	pick(false, a)
	a.maxHP = 2000
	pick(false, b)
	a.maxHP = 100
	a.data.AI.Aggressive = true
	pick(false, b)
	a.data.AI.Aggressive = false
	p.claims[a] = &huntingParty{}
	pick(false, b)
	p.claims[a] = p
	pick(false, a)
	foe := &participant{id: 19}
	foe.here.Store(&presence{})
	a.hate = map[*participant]int64{foe: 1}
	pick(false, b)
	a.hate = nil
	p.failedFields = map[bartzFieldSector]time.Time{bartzSector(a.point): now.Add(time.Minute)}
	pick(false, b)
	now = now.Add(time.Minute)
	pick(false, a)
	p.survey.avoid, p.survey.until = a.point, now.Add(time.Minute)
	pick(false, b)
}

func TestBartzFieldsHazards(t *testing.T) {
	p, spawn := bartzFieldsFixture(t)
	now := time.Now()
	raid := spawn(1, 1, 10)
	raid.raid = &raidParty{}
	spawn(2, 1, 100).z += 100
	spawn(3, 1, 150).hp = 0
	bad := spawn(4, 1, 170)
	safe := spawn(5, 1, 1700)
	x, y := bad.x, bad.y
	g := p.members[0].game
	g.damageArea = &damageArea{territory: territory{Min: bad.z - 50, Max: bad.z + 50, Nodes: []xy{{x - 10, y - 10}, {x + 10, y - 10}, {x + 10, y + 10}, {x - 10, y + 10}}}}
	if !p.chooseBartzField(now, 1, 1, false, false) || p.home != safe.point {
		t.Fatal("unsafe choice", p.home)
	}
	p.claims[safe] = &huntingParty{}
	if p.chooseBartzField(now, 1, 1, false, false) {
		t.Fatal("unsafe candidates did not fall back")
	}
}

func TestBartzFieldsRoute(t *testing.T) {
	p, spawn := bartzFieldsFixture(t)
	g := p.members[0].game
	g.geo = huntRidge(t, p.origin)
	goal := spawn(10, 1, 1500)
	goal.z += 128
	if !p.chooseBartzField(time.Now(), 1, 1, false, false) || p.home != goal.point {
		t.Fatal("missed stair detour")
	}
	if p.chooseBartzField(time.Now(), 1, 1, true, true) {
		t.Fatal("retrying stalled route")
	}
}

func TestBartzFieldsFallback(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_GROWTH", "")
	p, spawn := bartzFieldsFixture(t)
	for id := int32(2); id <= 11; id++ {
		spawn(id, 1, 2000+id)
	}
	n := spawn(1, 1, 1500)
	now := time.Now()
	p.failedFields = map[bartzFieldSector]time.Time{}
	for _, candidate := range p.campus.grounds[1] {
		p.failedFields[bartzSector(candidate.point)] = now.Add(time.Minute)
	}
	if p.chooseBartzField(now, 1, 1, false, false) {
		t.Fatal("failed field ranked")
	}
	p.chooseField(now)
	if p.home != n.point || !p.fieldFound {
		t.Fatal("stock fallback unavailable")
	}
}

func TestBartzFieldsNoAccessibleRoute(t *testing.T) {
	p, spawn := bartzFieldsFixture(t)
	now := time.Now()
	n := spawn(1, 1, 6000)
	g := p.members[0].game
	g.geo = huntRidge(t, p.origin)
	if g.geo.canMoveToTarget(p.origin, n.point, geoPolicy{}) {
		t.Fatal("expected blocked segment")
	}
	p.home = n.point
	p.chooseField(now)
	if p.fieldFound || p.home != p.origin {
		t.Fatal("fallback crossed a blocked route", p.home)
	}
	// A real gate makes the same spot reachable. The survey does not
	// teleport the hunter or pay a fee.
	gate := &npc{id: 71, data: &npcData{ID: 30001}, point: p.origin}
	p.campus.gates = []*npc{gate}
	g.gates = map[int32][]destination{30001: {{X: n.x, Y: n.y, Z: n.z, Item: 57, Fee: 5000}}}
	p.chooseField(now.Add(time.Minute))
	if !p.fieldFound || p.home != n.point || position(p.members[0].selected) != p.origin {
		t.Fatal("gate not evaluated safely", p.home)
	}
	n.z += 90
	p.chooseField(now.Add(2 * time.Minute))
	if p.fieldFound || p.home != p.origin {
		t.Fatal("fallback selected another floor", p.home)
	}
}

func TestBartzFieldsRespawn(t *testing.T) {
	p, spawn := bartzFieldsFixture(t)
	now := time.Now()
	n := spawn(1, 1, 600)
	n.hp = 0
	n.revive = now
	n.moved.Store(&point{x: spawnX + 800, y: spawnY, z: spawnZ})
	if !p.chooseBartzField(now, 1, 1, false, false) || p.home != n.point || n.hp != n.maxHP {
		t.Fatal("missed respawn or chose stale location", p.home)
	}
}
