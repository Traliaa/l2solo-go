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
