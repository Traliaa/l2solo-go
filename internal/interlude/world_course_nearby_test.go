package interlude

import (
	"testing"
	"time"
)

func TestOrdinaryCourseRidge(t *testing.T) {
	for _, mode := range []string{"reachable", "dead", "hidden", "other step", "ordinary hunt", "world two", "detour", "regroup"} {
		t.Run(mode, func(t *testing.T) { checkCourseRidge(t, mode) })
	}
}

func checkCourseRidge(t *testing.T, mode string) {
	b := []byte{1}
	for i := range 64 {
		z := int16(-4000)
		x, y := i/8, i%8
		if mode == "detour" && x == 3 {
			b = cell(b, z+256, 15)
			continue
		}
		if mode != "detour" && x >= 4 && x <= 6 && y >= 2 && y <= 4 && !(x == 5 && y == 3) {
			b = cell(b, z+256, 0)
			continue
		}
		b = cell(b, z, 15)
	}
	geo, err := parseRegion(append(b, flatMap(-4000)[3:]...))
	if err != nil {
		t.Fatal(err)
	}
	from := point{regionX + 24, regionY + 56, -4000}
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
	data := &npcData{ID: 20775, Type: "Monster"}
	data.Stats.Defence.Physical = 50
	blocked := &npc{id: 71, data: data, point: point{from.x + 64, from.y, from.z}, hp: 100, maxHP: 100}
	local := &npc{id: 72, data: data, point: point{from.x, from.y + 80, from.z}, hp: 100, maxHP: 100}
	s.visible[blocked.id], s.visible[local.id] = blocked, local
	if s.qaDirectMob(blocked, from, blocked.point) || !s.qaDirectMob(local, from, local.point) {
		t.Fatal("invalid ridge fixture")
	}
	now := time.Now()
	m := &courseMap{racial: true, byID: map[int32][]*npc{20775: {blocked, local}}}
	step := huntForCourse(20775)
	trip := &courseTrip{actor: s, step: step, profession: true, target: m.find(s, step, now), until: now.Add(time.Minute)}
	p := &huntingParty{members: []*play{s}, campus: m, trip: trip}
	switch mode {
	case "dead":
		local.hp = 0
	case "hidden":
		delete(s.visible, local.id)
	case "other step":
		m.byID[20775] = []*npc{blocked}
		local.data = &npcData{ID: 20042, Type: "Monster"}
		m.byID[20042] = []*npc{local}
	case "ordinary hunt":
		trip.profession = false
	case "world two":
		g.server.ID = 2
	case "regroup":
		p.members = append(p.members, &play{})
		w := worldTrio{g: g}
		w.formTeams(p.origin, []*play{s}, []*huntingParty{p})
		if len(w.parties) != 1 || w.parties[0].trip != trip {
			t.Fatal("lost route during regroup")
		}
	}
	if trip.target != blocked {
		t.Fatal("expected nearest initial target")
	}
	if busy, err := p.coursePulse(now); err != nil || !busy {
		t.Fatal(busy, err)
	}
	if mode == "detour" {
		if trip.target != blocked || s.closingOn != blocked || len(s.move.path) == 0 {
			t.Fatal("interrupted valid detour")
		}
		return
	}
	if s.auto != nil || s.closingOn != nil || len(s.move.path)+len(s.move.remaining) != 0 || s.target != blocked.id {
		t.Fatal("expected blocked attempt", s.target, s.closingOn != nil, len(s.move.path))
	}
	if mode != "reachable" && mode != "regroup" {
		if trip.target != blocked || trip.stalled != now.Add(3*time.Second) {
			t.Fatal("invalid fallback")
		}
		return
	}
	if busy, err := p.coursePulse(now.Add(200 * time.Millisecond)); err != nil || !busy {
		t.Fatal(busy, err)
	}
	if trip.target != local || s.target != local.id || (s.auto != local && s.closingOn != local && len(s.pending) == 0) {
		t.Fatalf("no attack on reachable quest mob: target=%d click=%d auto=%p closing=%p", trip.target.id, s.target, s.auto, s.closingOn)
	}
	if trip.until != now.Add(time.Minute) || position(s.selected) != from || s.selected.Xp != 0 || len(s.bag()) != 0 || s.journal[402] != 0 {
		t.Fatal("unexpected movement, deadline extension or quest progress")
	}
}
