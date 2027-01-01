package interlude

import (
	"testing"
	"time"
)

func TestOrdinaryFirstRouteClaim(t *testing.T) {
	for _, mode := range []string{"Topaz", "Kuruka", "dead", "wrong", "range", "ineligible"} {
		t.Run(mode, func(t *testing.T) { checkFirstRouteClaim(t, mode) })
	}
}

func checkFirstRouteClaim(t *testing.T, mode string) {
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	from := point{spawnX, spawnY, spawnZ}
	g := &Game{}
	g.server.ID = 1
	g.geo = geo
	c := fixtureRoster()[0]
	c.mods = &statMods{}
	c.reach, c.pSpeed, c.pAtk, c.hp = 100, 300, 50, 100
	g.classes, g.mods = roster{0: c}, c.mods
	user := "w1_starter_4"
	s := &play{ctx: t.Context(), stream: &stream{Conn: &packetSink{}}, game: g, user: user, worldBot: true, inside: true,
		selected: &character{OwnerName: user, ObjectID: 1, PosX: from.x, PosY: from.y, PosZ: from.z}, visible: make(map[int32]*npc), cell: cellID(from)}
	s.enter()
	defer s.leave()
	// Consume the planner's objective, without changing quest state or inventory.
	step := huntForCourse(20775)
	a, b := int32(20775), int32(20775)
	switch mode {
	case "Topaz":
		step = racialObjective(406, 1, s.count)
		a, b = 20035, 20042
	case "Kuruka":
		step = racialObjective(414, 1, s.count)
		a, b = 20320, 27045
	case "wrong":
		b = 20001
	}
	monster := func(id, kind, dx int32) *npc {
		d := &npcData{ID: kind, Type: "Monster"}
		d.Stats.Defence.Physical = 50
		return &npc{id: id, data: d, point: point{from.x + dx, from.y, from.z}, hp: 100, maxHP: 100}
	}
	first, next := monster(71, a, 48), monster(72, b, 80)
	s.visible[first.id] = first
	m := &courseMap{racial: true, byID: map[int32][]*npc{a: {first}}}
	now := time.Now()
	trip := &courseTrip{actor: s, step: step, profession: true, target: m.find(s, step, now), until: now.Add(time.Minute)}
	p := &huntingParty{members: []*play{s}, campus: m, trip: trip, home: from}
	if trip.target != first {
		t.Fatal("missing initial target")
	}
	rival := &participant{id: 101}
	rival.here.Store(&presence{point: first.point})
	first.hate = map[*participant]int64{rival: 1}
	if b != 27045 {
		m.byID[b] = append(m.byID[b], next)
	}
	s.visible[next.id] = next
	want := next
	switch mode {
	case "dead":
		next.hp = 0
		want = nil
	case "wrong":
		want = nil
	case "range":
		next.point.x = from.x + 900
		want = nil
	}
	if got := m.findTarget(s, step, now, true); got != want {
		t.Fatalf("local replacement = %p, want %p", got, want)
	}
	// A stale trip alone must not qualify a fresh starter for a profession hunt.
	if mode == "ineligible" {
		if busy, err := p.coursePulse(now); err != nil || !busy {
			t.Fatal("claim", busy, err)
		}
		if !trip.back || trip.target != first || s.auto != nil || s.closingOn != nil || len(s.pending) != 0 {
			t.Fatal("fresh starter accepted a stale profession trip")
		}
	}
	if first.enemy() != rival || first.hp != 100 || len(s.bag()) != 0 || s.selected.Xp != 0 {
		t.Fatal("changed the other hunt or starter progress")
	}
}
