package interlude

import (
	"testing"
	"time"
)

func TestBartzArrivalLimits(t *testing.T) {
	g, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		kind               bartzArrivalKind
		dx, offset, height int32
		want               bool
	}{
		{farmArrival, 89, 1, 0, true}, {farmArrival, 90, 1, 0, false},
		{farmArrival, 60, 240, 64, true}, {farmArrival, 60, 240, 65, false},
		{farmArrival, 80, -240, 60, false}, {followArrival, 350, -240, 0, true},
		{followArrival, 351, 1, 0, false}, {followArrival, 350, 240, 1, false},
		{followArrival, 300, 1, 110, true}, {followArrival, 300, -1, 111, false},
		{followArrival, 0, 0, 0, false}, {followArrival, 0, 241, 0, false},
		{followArrival, 0, -241, 0, false}, {0, 10, 160, 0, false},
	} {
		start := point{spawnX, spawnY, spawnZ + tc.height}
		marker := point{spawnX + tc.dx, spawnY, spawnZ + tc.offset}
		if got := g.bartzGroundArrival(tc.kind, start, marker); got != tc.want {
			t.Errorf("%+v: %v", tc, got)
		}
	}
}

func TestBartzArrivalLayers(t *testing.T) {
	from := point{regionX + 8, regionY + 8, -4000}
	to := point{from.x + 16, from.y, -3920}
	for _, name := range []string{"out", "back", "blocked", "other floor"} {
		t.Run(name, func(t *testing.T) {
			var b []byte
			if name == "other floor" {
				b = []byte{2}
				for range 64 {
					b = cell(append(b, 2), -4000, 15)
					b = cell(b, -3936, 15)
				}
			} else {
				b = []byte{1}
				for i := range 64 {
					mask := byte(15)
					switch {
					case name == "out" && i == 0:
						mask = 14
					case name == "back" && i == 8:
						mask = 13
					case name == "blocked" && i == 8:
						mask = 0
					}
					b = cell(b, -4000, mask)
				}
			}
			g, err := parseRegion(append(b, flatMap(-4000)[3:]...))
			if err != nil || g.bartzGroundArrival(farmArrival, from, to) || g.bartzGroundArrival(followArrival, from, to) {
				t.Fatal("accepted disconnected or one-way layers", err)
			}
		})
	}
}

func TestBartzArrivalFollow(t *testing.T) {
	for _, enabled := range []string{"1", "0"} {
		t.Run(enabled, func(t *testing.T) {
			p, a, b := orderTeam(t)
			t.Setenv("L2SOLO_BARTZ_FARM_ARRIVAL", enabled)
			t.Setenv("L2SOLO_BARTZ_OUTING_END", "1")
			now := time.Now()
			a.selected.PosZ += 200
			a.publishPeer()
			b.selected.PosX = a.selected.PosX - 320
			before := position(b.selected)
			r := a.actor.roster()
			g := a.game
			g.mu.Lock()
			issued := g.bartzOrderLocked(r, a.actor, "ко мне", now)
			g.mu.Unlock()
			busy, err := p.bartzRegroup(now)
			wantWalk := enabled == "0"
			if err != nil || !issued || busy != wantWalk || (len(b.move.path) > 0) != wantWalk || r.campOrder.Load().until.IsZero() == wantWalk || position(b.selected) != before {
				t.Fatal("unexpected follow result", issued, busy, err, len(b.move.path))
			}
		})
	}
}

func checkBartzFieldArrival(t *testing.T, s *play) point {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_FARM_ARRIVAL", "1")
	t.Setenv("L2SOLO_BARTZ_FARM_CONTACT", "1")
	t.Setenv("L2SOLO_BARTZ_FIELDS", "0")
	now := time.Now()
	from := position(s.selected)
	marker := point{from.x + 400, from.y, from.z + 96}
	n := &npc{id: 810021, point: marker, hp: 100, maxHP: 100, data: &npcData{ID: 20001, Type: "Monster", Level: 1}}
	n.data.Reward.XP = 10
	s.visible = map[int32]*npc{}
	p := &huntingParty{members: []*play{s}, home: from, origin: from, campus: &courseMap{grounds: map[int32][]*npc{1: {n}}}}
	if err := p.pulse(now); err != nil || !p.fieldFound || p.home != marker || len(s.move.path) == 0 {
		t.Fatal("ordinary farm walk not started", err, p.home, len(s.move.path))
	}
	original := s.huntWalk.from
	now = s.move.start.Add(10 * time.Second)
	if err := p.pulse(now); err != nil {
		t.Fatal(err)
	}
	arrived := position(s.selected)
	if distance2(arrived, marker) > 16 || arrived.z != from.z || p.home != marker || len(s.move.path) != 0 ||
		s.huntWalk.from != original || !p.bartzArrival(s, farmArrival, marker, now) {
		t.Fatal("arrival changed position, field marker or repeated click", from, arrived, p.home, s.huntWalk.from)
	}
	return arrived
}

func TestBartzArrivalField(t *testing.T) {
	p, _ := bartzFieldsFixture(t)
	s := p.members[0]
	s.actor.mapBot = true
	checkBartzFieldArrival(t, s)
}

func TestBartzArrivalRefusal(t *testing.T) {
	for _, name := range []string{"disabled", "world", "qa", "player", "store", "quest", "gate", "unknown", "unconfirmed", "waypoint", "moving", "foreign order", "raid"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("L2SOLO_BARTZ_FARM_ARRIVAL", "1")
			p, _ := bartzFieldsFixture(t)
			s := p.members[0]
			s.actor.mapBot = true
			p.home.x += 72
			p.home.z += 96
			p.fieldFound, p.fieldLevel = true, 1
			marker := p.home
			kind := farmArrival
			now := time.Now()
			if !p.bartzArrival(s, kind, marker, now) {
				t.Fatal("invalid baseline")
			}
			switch name {
			case "disabled":
				t.Setenv("L2SOLO_BARTZ_FARM_ARRIVAL", "")
			case "world":
				s.game.server.ID = 2
			case "qa":
				s.qaPilot = true
			case "player":
				s.worldBot = false
			case "store":
				s.managing = true
			case "quest":
				p.trip = &courseTrip{}
			case "gate":
				s.arrival = &npcArrival{}
			case "unknown":
				kind = 42
			case "unconfirmed":
				p.fieldFound = false
			case "waypoint":
				marker.x++
			case "moving":
				s.move.path = []point{marker}
			case "foreign order":
				kind = followArrival
			case "raid":
				p.raid.travel = &bartzTransit{}
			}
			if p.bartzArrival(s, kind, marker, now) {
				t.Fatal("accepted unrelated destination")
			}
			if name == "disabled" {
				s.visible = map[int32]*npc{}
				if err := p.pulse(now); err != nil || len(s.move.path) == 0 {
					t.Fatal("normal approach suppressed", err)
				}
			}
		})
	}
}

func testBartzArrivalStorage(t *testing.T, g *Game) {
	t.Helper()
	s := openBartzFarmStorage(t, g)
	defer s.leave()
	arrived := checkBartzFieldArrival(t, s)
	if err := s.savePosition(t.Context()); err != nil {
		t.Fatal(err)
	}
	var saved point
	if err := g.db.QueryRowContext(t.Context(), "SELECT pos_x,pos_y,pos_z FROM interlude_characters WHERE object_id=$1", s.actor.id).Scan(&saved.x, &saved.y, &saved.z); err != nil || saved != arrived {
		t.Fatal("expected actual landing, not marker height", saved, arrived, err)
	}
	t.Log("CT0 field walk reached the mapped surface; actual landing saved without a repeated click")
}
