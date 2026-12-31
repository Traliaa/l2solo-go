package interlude

import (
	"testing"
	"time"
)

func TestBartzFieldDefenseThresholds(t *testing.T) {
	for _, tc := range []struct {
		diff          int32
		hp            float64
		support, want bool
	}{
		{8, 1, false, false}, {9, 1, false, true}, {0, .4, false, false}, {0, .39999, false, true},
		{-3, 1, true, true}, {-4, 1, true, false}, {-3, 1, false, false}, {-4, .39, true, true},
	} {
		if got := fieldRetreat(tc.diff, tc.hp, tc.support); got != tc.want {
			t.Fatal(tc, got)
		}
	}
}

func fieldDefenseFixture(t *testing.T) (*huntingParty, *play, *play) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_FIELD_DEFENSE", "1")
	b, a := peerPair(t)
	g := b.game
	g.server.ID = 1
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	g.geo = geo
	b.worldBot, b.actor.mapBot = true, true
	for _, s := range []*play{b, a} {
		s.ctx = t.Context()
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = spawnX, spawnY, spawnZ
		if s == a {
			s.selected.PosX += 100
		}
		s.publishPeer()
	}
	if err := b.syncPeers(); err != nil {
		t.Fatal(err)
	}
	return &huntingParty{members: []*play{b}, home: position(b.selected)}, b, a
}

func fieldDefenseHit(t *testing.T, b, a *play) time.Time {
	t.Helper()
	if err := b.settlePlayerHit(a.actor, b.actor, b.actor.view.Load().generation, .65*b.health, pkContext{}); err != nil {
		t.Fatal(err)
	}
	e := b.huntWalk.defense
	if e == nil {
		t.Fatal("missing confirmed threat", b.health)
	}
	return e.at
}

func checkFieldWalk(t *testing.T, p *huntingParty, b, a *play) {
	t.Helper()
	from, enemy := position(b.selected), position(a.selected)
	now := fieldDefenseHit(t, b, a)
	if err := p.pulse(now.Add(time.Millisecond)); err != nil || len(b.move.path) == 0 || position(b.selected) != from {
		t.Fatal("expected ordinary walk", err, len(b.move.path))
	}
	dest := b.move.path[len(b.move.path)-1]
	if distance2(dest, enemy) <= distance2(from, enemy) || distance2(from, dest) < 840 || b.target == a.actor.id || b.auto != nil || len(b.pending) != 0 {
		t.Fatal("not a retreat", from, enemy, dest)
	}
	b.advance(b.move.start.Add(time.Minute))
	if position(b.selected) != dest || position(a.selected) != enemy || b.huntWalk.defense == nil {
		t.Fatal("movement not completed")
	}
	if busy, err := p.bartzFieldDefense(b, now.Add(time.Second)); err != nil || busy || b.huntWalk.defense != nil || len(b.move.path) > 0 {
		t.Fatal("repeat move", err)
	}
}

func TestBartzFieldDefenseWalk(t *testing.T) {
	p, b, a := fieldDefenseFixture(t)
	checkFieldWalk(t, p, b, a)
}

func TestBartzFieldDefenseRejectHit(t *testing.T) {
	for _, mode := range []string{"off", "qa", "world", "local", "guest", "bot", "dead", "group", "duel", "olympiad", "siege", "invisible", "far", "stale", "blocked", "miss", "forty"} {
		t.Run(mode, func(t *testing.T) {
			_, b, a := fieldDefenseFixture(t)
			facts := pkContext{}
			damage := 65.
			life := b.actor.view.Load().generation
			switch mode {
			case "off":
				t.Setenv("L2SOLO_BARTZ_FIELD_DEFENSE", "")
			case "qa":
				b.qaPilot = true
			case "world":
				b.game.server.ID = 2
			case "local":
				b.localMapBot = true
			case "guest":
				b.worldBot = false
			case "bot":
				a.actor.mapBot = true
			case "dead":
				a.health = 0
				a.publishPeer()
			case "group":
				r := &partyRoster{members: []*participant{a.actor, b.actor}}
				b.actor.party.Store(r)
				a.actor.party.Store(r)
				defer b.actor.party.Store(nil)
				defer a.actor.party.Store(nil)
			case "duel":
				facts.bothDueling = true
			case "olympiad":
				facts.olympiad = true
			case "siege":
				facts.bothSieging = true
			case "invisible":
				delete(b.peers, a.actor.id)
			case "far":
				a.selected.PosX = spawnX + 1451
				a.publishPeer()
			case "stale":
				life++
			case "blocked":
				b.boosts = map[int32]herbEffect{367: {until: time.Now().Add(time.Minute)}}
			case "miss":
				damage = 0
			case "forty":
				damage = 60
			}
			if err := b.settlePlayerHit(a.actor, b.actor, life, damage, facts); err != nil || b.huntWalk.defense != nil {
				t.Fatal("unexpected event", err, b.health)
			}
		})
	}
}

func TestBartzFieldDefenseRecheck(t *testing.T) {
	for _, mode := range []string{"expired", "edge", "clock", "died", "source dead", "new life", "replaced", "map", "match", "trip", "town", "route", "danger", "heal", "side", "pending"} {
		t.Run(mode, func(t *testing.T) {
			p, b, a := fieldDefenseFixture(t)
			now := fieldDefenseHit(t, b, a)
			want := false
			wait := false
			switch mode {
			case "expired":
				now = now.Add(20*time.Second + 1)
			case "edge":
				now = now.Add(20 * time.Second)
				want = true
			case "clock":
				now = now.Add(-time.Millisecond)
			case "died":
				b.health = 0
			case "source dead":
				a.health = 0
				a.publishPeer()
			case "new life":
				a.health = 0
				a.publishPeer()
				a.health = 100
				a.publishPeer()
			case "replaced":
				delete(b.peers, a.actor.id)
			case "map":
				b.game.geo = &region{}
			case "match":
				a.actor.match.Store(&matchSeat{})
				defer a.actor.match.Store(nil)
			case "trip":
				p.trip = &courseTrip{}
			case "town":
				p.campus = &courseMap{gates: []*npc{{point: position(b.selected)}}}
			case "route":
				b.game.geo.tiles = map[[2]int32]*region{}
			case "side", "danger":
				span := int32(1100)
				if mode == "side" {
					span = 60
					want = true
				}
				x, y := int32(spawnX-400), int32(spawnY)
				b.game.damageArea = &damageArea{territory: territory{Min: spawnZ - 1, Max: spawnZ + 1, Nodes: []xy{{x - span, y - span}, {x + span, y - span}, {x + span, y + span}, {x - span, y + span}}}}
			case "heal":
				b.pending = []impact{{heal: &skillDefinition{ID: 1011}}}
				wait = true
			case "pending":
				b.auto = &npc{}
				b.pending = []impact{{target: b.auto}}
				wait = true
			}
			busy, err := p.bartzFieldDefense(b, now)
			if err != nil || busy != (want || wait) || (len(b.move.path) != 0) != want {
				t.Fatal(err, busy, len(b.move.path))
			}
			if wait && (len(b.pending) != 1 || b.huntWalk.defense == nil || b.auto != nil) {
				t.Fatal("interrupted pending skill or repeated attack")
			}
			if mode == "side" && b.move.path[len(b.move.path)-1].y == spawnY {
				t.Fatal("crossed damage strip")
			}
		})
	}
}

func testBartzFieldDefenseStorage(t *testing.T, g *Game) {
	t.Helper()
	player := guildStoragePlayers(t, g)
	t.Setenv(guildRecruitFlag, "")
	t.Setenv("L2SOLO_BARTZ_FIELD_DEFENSE", "1")
	b := player("w1_starter_4", "Wayfinder", true, "")
	defer b.leave()
	a := player("observer", "Visitor", false, "")
	defer a.leave()
	if err := b.syncPeers(); err != nil {
		t.Fatal(err)
	}
	from := position(b.selected)
	p := &huntingParty{members: []*play{b}, home: from}
	checkFieldWalk(t, p, b, a)
	if err := b.savePosition(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, s := range []*play{b, a} {
		var at point
		var xp, pk int64
		if err := g.db.QueryRowContext(t.Context(), "SELECT pos_x,pos_y,pos_z,xp,pk_kills FROM interlude_characters WHERE object_id=$1", s.actor.id).Scan(&at.x, &at.y, &at.z, &xp, &pk); err != nil {
			t.Fatal(err)
		}
		if at != position(s.selected) || (at != from) != (s == b) || xp != 0 || pk != 0 {
			t.Fatal("unexpected field result", s.user, at, xp, pk)
		}
	}
	t.Log("settled nonlethal player damage, saved bot retreat without retaliation")
}
