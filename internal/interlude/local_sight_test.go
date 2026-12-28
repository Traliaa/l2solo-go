//go:build localdev && botworldtest

package interlude

import (
	"maps"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func sightSession(g *Game, id int32) *play {
	s := &play{game: g, inside: true, stream: &stream{Conn: botSink{}}, selected: &storage.InterludeCharacter{ObjectID: id}}
	s.actor = &participant{id: id}
	s.actor.here.Store(&presence{})
	s.health = 100
	return s
}

func TestLocalSightTransitions(t *testing.T) {
	now := time.Unix(1000, 0)
	g := new(Game)
	g.mods = &statMods{}
	n := &npc{id: 100, maxHP: 50, hp: 50, data: &npcData{Type: "Monster"}}
	marker := &npc{id: 101, data: &npcData{Type: "Folk"}}
	g.npcs = cells{point{}: {marker, n}}
	g.mobiles = []*npc{n}
	a, b, reference := sightSession(g, 1), sightSession(g, 2), sightSession(g, 3)
	var x localSight
	check := func() {
		t.Helper()
		x.begin(g)
		x.attach(a)
		x.attach(b)
		reference.selected.PosX = a.selected.PosX
		if err := reference.syncNPCs(); err != nil {
			t.Fatal(err)
		}
		if !maps.Equal(a.visible, reference.visible) || !maps.Equal(a.observed, reference.observed) {
			t.Fatal("different visibility", a.visible, reference.visible)
		}
		x.prepare(now)
		x.snapshot(now)
	}
	check()
	g.duty = &dutyData{}
	ghost := &npc{id: 102, data: &npcData{Type: "Folk"}}
	g.spirits.live = map[*npc]time.Time{ghost: time.Now().Add(time.Hour)}
	check()
	if a.spiritCount != 1 || a.visible[ghost.id] != ghost || len(x.targets[a.cell]) != 1 {
		t.Fatal("temporary NPC misclassified")
	}
	a.target = ghost.id
	g.spirits.live[ghost] = time.Now().Add(-time.Second)
	check()
	if a.spiritCount != 0 || a.target != 0 || a.visible[ghost.id] != nil {
		t.Fatal("expired spirit retained")
	}
	first := x.views[a.cell]
	check()
	if len(x.views) != 1 || first != x.views[b.cell] || len(x.targets[a.cell]) != 1 {
		t.Fatal("cell was not shared")
	}
	a.target = n.id
	a.pending = []impact{{target: n}}
	n.moved.Store(&point{x: 4096})
	b.selected.PosX = 4096
	check()
	if a.target != 0 || len(a.pending) != 0 || b.visible[n.id] != n || b.visible[marker.id] != nil || len(x.targets[a.cell]) != 0 {
		t.Fatal("stale visibility or impact")
	}
	a.selected.PosX = 4096
	check()
	if len(x.views) != 1 || len(x.targets) != 1 {
		t.Fatal("empty cell retained")
	}
	n.hp = 0
	n.revive = now.Add(time.Second)
	check()
	if len(x.targets[b.cell]) != 0 {
		t.Fatal("dead target cached")
	}
	now = n.revive
	check()
	check() // respawn returns a moving monster to its spawn cell
	if b.visible[n.id] != nil {
		t.Fatal("respawn remained in old cell")
	}
	a.selected.PosX = 0
	check()
	if len(x.targets[a.cell]) != 1 || a.visible[n.id] != n {
		t.Fatal("spawn not restored")
	}
}

func TestLocalSightReactions(t *testing.T) {
	now := time.Unix(1000, 0)
	g := new(Game)
	a, b := sightSession(g, 1), sightSession(g, 2)
	n := &npc{id: 100, hp: 50, maxHP: 50, data: &npcData{Type: "Monster"}}
	g.npcs = cells{point{}: {n}}
	g.mobiles = []*npc{n}
	n.ready = now.Add(time.Hour)
	n.hate = map[*participant]int64{b.actor: 2}
	n.victim, n.amount, n.hit = a.actor, 12, now
	var x localSight
	x.begin(g)
	x.attach(a)
	x.attach(b)
	x.prepare(now)
	for _, s := range []*play{a, b} {
		if err := x.respond(s, now); err != nil {
			t.Fatal(err)
		}
	}
	x.snapshot(now)
	if a.health != 88 || b.health != 100 || x.states[n].enemy != b.actor {
		t.Fatal("missed victim or wrong enemy")
	}
	// Newly launched attacks must not wait for the next cached hate list.
	x.begin(g)
	x.attach(a)
	x.prepare(now)
	a.target = n.id
	n.hate[a.actor] = 3
	n.victim, n.amount = a.actor, 5
	if err := x.respond(a, now); err != nil {
		t.Fatal(err)
	}
	x.snapshot(now)
	if a.health != 83 || x.states[n].enemy != a.actor {
		t.Fatal("new attack hidden by cache")
	}
}

func TestSharedContact(t *testing.T) {
	now := time.Unix(1000, 0)
	g := new(Game)
	a, b := sightSession(g, 1), sightSession(g, 2)
	b.selected.PosX = 2048
	n := &npc{id: 100, hp: 50, maxHP: 50, data: &npcData{Type: "Monster"}}
	n.hate = map[*participant]int64{a.actor: 1}
	g.mobiles = []*npc{n}
	var x localSight
	step := func() {
		x.begin(g)
		x.attach(a)
		x.attach(b)
		x.prepare(now)
		x.snapshot(now)
	}
	step()
	if a.cell == b.cell || len(x.seen) != 1 || len(x.reactions[a.actor]) != 1 || len(x.threats[a.actor]) != 1 || len(x.targets[a.cell]) != 1 || len(x.targets[b.cell]) != 1 {
		t.Fatal("duplicate or missing contact")
	}
	x.settling = map[*npc]bool{n: true}
	step()
	if len(x.targets[a.cell])+len(x.targets[b.cell]) != 0 {
		t.Fatal("stale state during settlement")
	}
	g.mobiles = nil
	step()
	if len(x.contacts)+len(x.seen) != 0 {
		t.Fatal("removed contact retained")
	}
}

func TestLocalSightIncremental(t *testing.T) {
	g := new(Game)
	n := &npc{id: 100, hp: 1, maxHP: 1, data: &npcData{Type: "Monster"}}
	other := &npc{id: 101, hp: 1, maxHP: 1, data: n.data}
	g.npcs = cells{point{}: {n, other}}
	g.mobiles = []*npc{n, other}
	a, b := sightSession(g, 1), sightSession(g, 2)
	b.selected.PosX = 20000
	var x localSight
	refresh := func() {
		x.begin(g)
		x.attach(a)
		x.attach(b)
	}
	refresh()
	near, far := x.views[a.cell], x.views[b.cell]
	n.moved.Store(&point{x: 100})
	refresh()
	if x.views[a.cell] != near || a.observed[n.id].x != 100 {
		t.Fatal("in-cell move rebuilt or lost")
	}
	n.moved.Store(&point{x: 4096})
	x.refreshMoves([]*play{a, b})
	if x.views[b.cell] != far || a.visible[n.id] != nil || x.slots[other] != 0 || len(x.mobile[cellID(other.point)]) != 1 {
		t.Fatal("cell crossing invalidated unrelated observers or slots")
	}
	g.mobiles = nil
	refresh()
	if len(x.positions)+len(x.slots)+len(x.mobile) != 0 {
		t.Fatal("despawn retained")
	}
}

func TestLocalPursuitLosesObserver(t *testing.T) {
	now := time.Unix(1000, 0)
	g := new(Game)
	g.mods = &statMods{}
	var err error
	g.geo, err = parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	s := sightSession(g, 1)
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = spawnX, spawnY, spawnZ
	at := position(s.selected)
	s.actor.here.Store(&presence{point: at})
	n := &npc{id: 100, point: at, hp: 50, maxHP: 50, data: &npcData{Type: "Monster"}}
	n.data.AI.Aggressive = true
	n.data.AI.AggroRange = 500
	n.data.Stats.Run.Speed = 150
	n.data.Stats.Walk.Speed = 100
	g.mobiles = []*npc{n}
	g.npcs = cells{cellID(at): {n}}
	var x localSight
	tick := func() {
		x.begin(g)
		x.attach(s)
		x.prepare(now)
		x.snapshot(now)
	}
	tick()
	if botEnemy(n) != s.actor || len(n.damage) > 0 {
		t.Fatal("proximity gave damage or missed target")
	}
	moved := at
	moved.x += 450
	n.moved.Store(&moved)
	s.selected.PosX += 8000
	s.actor.here.Store(&presence{point: position(s.selected)})
	tick()
	if len(s.visible) != 0 || n.homePath == nil || botEnemy(n) != nil {
		t.Fatal("unseen monster did not disengage")
	}
	now = now.Add(5 * time.Second)
	tick()
	if n.location() != at || len(x.pursuing) != 0 {
		t.Fatal("home movement stopped outside view")
	}
}
