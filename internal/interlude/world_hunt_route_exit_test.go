package interlude

import (
	"testing"
	"time"
)

func TestOrdinaryHuntVillageExit(t *testing.T) {
	for _, mode := range []string{"blocked", "walk only", "mentor visible", "dead spawn", "high spawn", "gate level"} {
		t.Run(mode, func(t *testing.T) { checkHuntVillageExit(t, mode) })
	}
}

func checkHuntVillageExit(t *testing.T, mode string) {
	t.Setenv("L2SOLO_BARTZ_FIELDS", "")
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	from := point{regionX + 5, spawnY, spawnZ}
	g := &Game{}
	g.server.ID = 1
	g.geo = geo
	c := fixtureRoster()[0]
	c.mods = &statMods{}
	c.hp = 100
	g.classes, g.mods = roster{0: c}, c.mods
	user := "w1_starter_4"
	s := &play{ctx: t.Context(), stream: &stream{Conn: &packetSink{}}, game: g, user: user, worldBot: true, inside: true,
		selected: &character{OwnerName: user, ObjectID: 1, PosX: from.x, PosY: from.y, PosZ: from.z}, visible: make(map[int32]*npc), cell: cellID(from)}
	s.enter()
	defer s.leave()
	field := point{from.x + 6000, from.y, from.z}
	mob := &npc{id: 72, data: &npcData{ID: 20006, Type: "Monster", Level: 1}, point: field, hp: 100, maxHP: 100}
	mob.data.Reward.XP = 10
	gate := &npc{id: 71, data: &npcData{ID: 30001, Type: "Teleporter"}, point: point{regionX - 5, from.y, from.z}}
	s.visible[gate.id] = gate
	g.gates = map[int32][]destination{30001: {{X: field.x, Y: field.y, Z: field.z}}}
	m := &courseMap{racial: true, gates: []*npc{gate}, grounds: map[int32][]*npc{1: {mob}}}
	p := &huntingParty{members: []*play{s}, campus: m, origin: from, home: from}
	now := time.Now()
	if n, _ := m.gate(s, field, now); n != gate || geo.canSeeTarget(from, gate.point) {
		t.Fatal("expected blocked short route")
	}
	switch mode {
	case "walk only":
		m.gates = nil
	case "mentor visible":
		s.visible[99] = &npc{id: 99, point: from, data: &npcData{ID: 30009, Type: "Folk"}}
	case "dead spawn", "high spawn":
		near := &npc{id: 73, point: point{from.x + 500, from.y, from.z}, data: &npcData{ID: 20007, Type: "Monster", Level: 1}, maxHP: 100}
		near.data.Reward.XP = 10
		if mode == "high spawn" {
			near.data.Level, near.hp = 7, 100
		}
		m.grounds[near.data.Level] = append(m.grounds[near.data.Level], near)
	case "gate level":
		g.gates[30001][0].Min = 20
	}
	for i := range 3 {
		if err := p.pulse(now.Add(time.Duration(i) * 200 * time.Millisecond)); err != nil {
			t.Fatal(err)
		}
		if p.trip != nil || p.focus != nil || p.home != field || !p.fieldFound {
			t.Fatal("wrong field or errand", p.home, p.trip, p.focus)
		}
	}
	if len(s.move.path) == 0 || position(s.selected).x <= from.x || distance3(position(s.selected), field) >= distance3(from, field) {
		t.Fatal("stuck at rejected gate", position(s.selected), len(s.move.path))
	}
	if len(s.bag()) != 0 || s.selected.Xp != 0 || s.arrival != nil {
		t.Fatal("unexpected progress or teleport")
	}
	if mode == "walk only" || mode == "gate level" {
		if !s.qaTravel.gateRetry[gate].IsZero() {
			t.Fatal("attempted unavailable route")
		}
		return
	}
	if s.qaTravel.gateRetry[gate] != now.Add(time.Minute) {
		t.Fatal("retry deadline changed")
	}
	if n, _ := m.courseGate(s, field, now.Add(time.Minute), true); n != gate {
		t.Fatal("permanent gate exclusion")
	}
}
