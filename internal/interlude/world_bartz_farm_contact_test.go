package interlude

import (
	"encoding/json"
	"testing"
	"time"
)

func contactWalk(t *testing.T, s *play) (*huntingParty, *npc, time.Time) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_FARM_CONTACT", "1")
	t.Setenv("L2SOLO_BARTZ_FIELDS", "1")
	level := s.base().level
	start := position(s.selected)
	mob := func(id, x int32) *npc {
		n := &npc{id: id, data: &npcData{ID: 20001, Type: "Monster", Level: level}, point: point{x, start.y, start.z}, hp: 500, maxHP: 500}
		n.data.Reward.XP = 10
		n.data.Stats.Defence.Physical = 50
		return n
	}
	field := mob(810011, start.x+1800)
	p := &huntingParty{home: start, origin: start, members: []*play{s}, campus: &courseMap{grounds: map[int32][]*npc{level: {field}}}, claims: huntClaims{}}
	s.visible = map[int32]*npc{}
	now := time.Now()
	if err := p.pulse(now); err != nil || p.home != field.point || s.huntWalk.farm == nil {
		t.Fatal("missing selected field walk", err, p.home, field.point, s.base().level, len(s.move.path))
	}
	n := mob(810012, start.x-200)
	p.campus.grounds[level] = append(p.campus.grounds[level], n)
	s.visible[n.id] = n
	n.provoke(s.actor)
	if err := p.pulse(s.move.start.Add(time.Millisecond)); err != nil || p.home != field.point || p.focus != nil || len(s.move.path) == 0 {
		t.Fatal("premature camp before the last 1550", err)
	}
	return p, n, s.move.start.Add(time.Duration(400 * float64(time.Second) / float64(s.speed())))
}

func contactFixture(t *testing.T) (*huntingParty, *npc, time.Time) {
	t.Helper()
	p, _ := bartzFieldsFixture(t)
	s := p.members[0]
	s.actor.mapBot = true
	return contactWalk(t, s)
}

func checkContactPulse(t *testing.T, p *huntingParty, n *npc, now time.Time) {
	t.Helper()
	s := p.members[0]
	if err := p.pulse(now); err != nil || p.focus != n || s.closingOn != n || p.home != position(s.selected) ||
		p.home == p.origin || s.huntWalk.farm != nil || !p.nextField.After(now) {
		t.Fatal("expected ordinary CT0 response at local camp", err, p.home, p.focus == n, s.closingOn == n, position(s.selected))
	}
}

func TestBartzFarmContactPulse(t *testing.T) {
	p, n, now := contactFixture(t)
	checkContactPulse(t, p, n, now)
}

func TestBartzFarmContactLimits(t *testing.T) {
	if !closeToFarm(point{}, point{1550, 0, -360}) || !closeToFarm(point{}, point{0, 1550, 360}) ||
		closeToFarm(point{}, point{1550, 1, 0}) || closeToFarm(point{}, point{0, 0, -361}) {
		t.Fatal("wrong planar distance or height limit")
	}
	p, n, now := contactFixture(t)
	s := p.members[0]
	s.advance(now)
	n.x = s.selected.PosX - 1400
	if err := p.bartzFarmContact(now); err != nil || p.focus != n {
		t.Fatal("rejected 1400", err)
	}
}

func TestBartzFarmContactRefusals(t *testing.T) {
	for _, name := range []string{"off", "world", "qa", "party", "guest", "dead", "new route", "goal", "trip", "pending", "arrival", "match", "siege", "town", "level", "distant", "floor", "unseen", "stone", "boss", "guard", "foreign", "claimed", "idle", "unlisted", "killed"} {
		t.Run(name, func(t *testing.T) {
			p, n, now := contactFixture(t)
			s := p.members[0]
			s.advance(now)
			switch name {
			case "off":
				t.Setenv("L2SOLO_BARTZ_FARM_CONTACT", "0")
			case "world":
				s.game.server.ID = 2
			case "qa":
				s.qaPilot = true
			case "party":
				s.actor.party.Store(&partyRoster{members: []*participant{s.actor, &participant{id: 22}}})
				defer s.actor.party.Store(nil)
			case "guest":
				s.actor.mapBot = false
			case "dead":
				s.health = 0
			case "new route":
				s.move.path = append([]point(nil), s.move.path...)
			case "goal":
				p.home.x++
			case "trip":
				p.trip = &courseTrip{}
			case "pending":
				s.pending = []impact{{}}
			case "arrival":
				s.arrival = &npcArrival{}
			case "match":
				s.actor.match.Store(&matchSeat{})
				defer s.actor.match.Store(nil)
			case "siege":
				s.battlefield = &NobleField{castle: CastleField{Inside: func(int32, int32, int32) bool { return true }}}
				defer func() { s.battlefield = nil }()
			case "town":
				p.campus.gates = []*npc{{point: position(s.selected)}}
			case "level":
				n.data.Level += 3
				p.campus.grounds[n.data.Level] = []*npc{n}
			case "distant":
				n.x = s.selected.PosX - 1401
			case "floor":
				n.z += 600
			case "unseen":
				delete(s.visible, n.id)
			case "stone":
				n.curses = map[string]appliedCurse{"TURN_STONE": {until: now.Add(time.Minute)}}
			case "boss":
				n.data.Type = "RaidBoss"
			case "guard":
				n.raid = &raidParty{}
			case "foreign":
				n.damage[&participant{id: 42}] = 10
			case "claimed":
				p.claims[n] = &huntingParty{}
			case "idle":
				n.hate = nil
			case "unlisted":
				delete(p.campus.grounds, n.data.Level)
			case "killed":
				n.hp = 0
			}
			before, home := s.move.path, p.home
			if err := p.bartzFarmContact(now); err != nil || p.focus != nil || p.home != home || len(s.move.path) != len(before) || &s.move.path[0] != &before[0] {
				t.Fatal("changed route on refusal", err)
			}
		})
	}
}

// Called only by TestWorldOneTrio on its disposable PostgreSQL cluster.
func openBartzFarmStorage(t *testing.T, g *Game) *play {
	t.Helper()
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const user = "w1_starter_4"
	g.kits = map[int32]json.RawMessage{0: json.RawMessage("[]")}
	g.npcs = cells{}
	_, err := g.db.ExecContext(ctx, "INSERT INTO player_accounts(username,password_hash) VALUES ($1,'ordinary')", user)
	must(err)
	var id int32
	must(g.db.QueryRowContext(ctx, `INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z,xp)
 VALUES ($1,0,'Wayfinder',0,0,0,0,0,-71354,258267,-3104,0) RETURNING object_id`, user).Scan(&id))
	_, err = g.db.ExecContext(ctx, "INSERT INTO interlude_bags(character_id) VALUES ($1)", id)
	must(err)
	s := &play{ctx: ctx, game: g, user: user, worldBot: true, stream: &stream{Conn: &packetSink{}}}
	must(s.list(ctx))
	must(s.process(ctx, packet{13}.ints(0)))
	must(s.process(ctx, packet{3}))
	s.publishPeer()
	return s
}

func testBartzContactStorage(t *testing.T, g *Game) {
	t.Helper()
	ctx := t.Context()
	s := openBartzFarmStorage(t, g)
	defer s.leave()
	p, n, now := contactWalk(t, s)
	checkContactPulse(t, p, n, now)
	if err := s.savePosition(ctx); err != nil {
		t.Fatal(err)
	}
	var saved point
	var xp int64
	if err := g.db.QueryRowContext(ctx, "SELECT pos_x,pos_y,pos_z,xp FROM interlude_characters WHERE object_id=$1", s.actor.id).Scan(&saved.x, &saved.y, &saved.z, &xp); err != nil {
		t.Fatal(err)
	}
	if saved != p.home || xp != 0 {
		t.Fatal("unexpected saved arrival or award", saved, p.home, xp)
	}
	t.Log("solo field contact, ordinary pursuit and saved local position without free XP")
}
