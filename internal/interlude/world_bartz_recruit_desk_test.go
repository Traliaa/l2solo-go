package interlude

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

const recruitDeskFlag = "L2SOLO_BARTZ_RECRUIT_DESK"

func deskFixture(t *testing.T) (*worldTrio, []*play, time.Time) {
	t.Helper()
	t.Setenv(recruitDeskFlag, "1")
	w, all := meetupFixture(t)
	w.members = all
	now := time.Now()
	at := point{spawnX, spawnY, spawnZ}
	for _, s := range all {
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = at.x, at.y, at.z
		s.actor.here.Store(&presence{at, 40})
	}
	c := w.g.classes[15]
	c.mSpeed = 333
	w.g.classes[15] = c
	w.parties = []*huntingParty{{members: all[:2:2]}, {members: all[5:]}}
	if !w.parties[0].assemble(now) {
		t.Fatal("missing initial duo")
	}
	return w, all, now
}

func TestBartzRecruitDeskRoles(t *testing.T) {
	w, all, now := deskFixture(t)
	for _, i := range []int{3, 2} {
		s := all[i]
		s.learned = []skillDefinition{aidRank(1011)}
		s.mp = 50
		if !s.deskRole(now).healing {
			t.Fatal("castable cleric ignored", s.base().mSpeed)
		}
		w.parties = append(w.parties, &huntingParty{members: []*play{s}})
	}
	all[2].mp = 0
	if all[2].deskRole(now).healing {
		t.Fatal("no mana")
	}
	all[2].mp = 50
	if !publicPartyRole(97, "хил") || !publicPartyRole(90, "танк") {
		t.Fatal("third job")
	}
	old := all[0].actor.roster()
	w.recruitHunters(now, nil)
	r := all[2].actor.roster()
	if r == nil || r.cursor != old.cursor || r.mode != old.mode || r.members[0] != all[0].actor || len(w.parties) != 3 || w.parties[0].members[2] != all[2] || all[3].actor.roster() != nil || all[5].actor.roster() != nil {
		t.Fatal("missing healer or incorrect tie-break")
	}
	if len(all[2].inbox) == 0 || (<-all[2].inbox)[0] != 0x39 {
		t.Fatal("missing CT0 request")
	}
}

func TestBartzRecruitDeskReject(t *testing.T) {
	for _, why := range []string{"off", "qa", "world", "protected", "player", "dead", "leader", "channel", "room", "market", "meeting", "trade", "attack", "origin", "gap", "distance", "occupied", "pending", "stale", "name", "trip", "rest", "needsHeal"} {
		t.Run(why, func(t *testing.T) {
			w, all, now := deskFixture(t)
			p, single := w.parties[0], w.parties[1]
			a, b, c := all[0], all[1], all[5]
			var occupied *huntingParty
			switch why {
			case "off":
				t.Setenv(recruitDeskFlag, "")
			case "qa":
				w.qa = true
			case "world":
				w.g.server.ID = 2
			case "protected":
				c.user = "world1_trio_1"
				c.selected.OwnerName = c.user
				c.actor.owner = c.user
			case "player":
				b.worldBot = false
			case "dead":
				c.health = 0
			case "leader":
				p.members[0], p.members[1] = p.members[1], p.members[0]
			case "channel":
				a.actor.roster().channelPool = true
			case "room":
				c.actor.waiting = true
			case "market":
				c.managing = true
			case "meeting":
				w.giranStalls.meet.active = map[*play]*bazaarMeet{c: {}}
			case "trade":
				c.actor.deal = &tradeEnd{}
				defer func() { c.actor.deal = nil }()
			case "attack":
				p.focus = &npc{}
			case "origin":
				single.origin.x++
			case "gap":
				b.actor.here.Store(&presence{level: 36})
				c.actor.here.Store(&presence{level: 43})
			case "distance":
				c.selected.PosX += 1601
			case "occupied":
				occupied = single
			case "pending":
				b.actor.pendingInvite.Store(true)
			case "stale":
				delete(w.g.chat, c.actor)
				defer func() { w.g.chat[c.actor] = c.inbox }()
			case "name":
				all[4].actor.name = c.actor.name
			case "trip":
				p.trip = &courseTrip{}
			case "rest":
				single.resting = true
			case "needsHeal":
				single.members[0] = all[2]
			}
			w.recruitHunters(now, occupied)
			if len(w.parties) != 2 || len(p.members) != 2 || c.actor.roster() != nil || a.actor.invite != nil || c.actor.invite != nil {
				t.Fatal("unexpected reinforcement", why)
			}
		})
	}
}

func TestBartzRecruitDeskRetry(t *testing.T) {
	w, all, now := deskFixture(t)
	s := all[5]
	s.actor.here.Store(&presence{level: 46})
	for len(s.inbox) < cap(s.inbox) {
		s.inbox <- packet{37}
	}
	w.recruitHunters(now, nil)
	if len(w.parties) != 2 || all[0].actor.pendingInvite.Load() || s.actor.pendingInvite.Load() {
		t.Fatal("failed send reserved a seat")
	}
	<-s.inbox
	w.recruitHunters(now.Add(2*time.Second), nil)
	if len(w.parties) != 2 {
		t.Fatal("early retry")
	}
	w.recruitHunters(now.Add(3*time.Second), nil)
	if len(w.parties) != 1 || s.actor.roster() != all[0].actor.roster() {
		t.Fatal("failed to retry at span boundary")
	}
}

func TestBartzRecruitDeskOneLeader(t *testing.T) {
	w, all, now := deskFixture(t)
	other := &huntingParty{members: []*play{all[4], all[3]}}
	if !other.assemble(now) {
		t.Fatal("second duo")
	}
	w.parties = append(w.parties, other)
	w.recruitHunters(now, nil)
	w.recruitHunters(now.Add(4*time.Second), nil)
	if len(w.parties) != 2 || len(other.members) != 2 || all[5].actor.roster() != all[0].actor.roster() || all[5].actor.roster() == all[4].actor.roster() {
		t.Fatal("singleton was shared")
	}
}

func TestBartzRecruitDeskReorganize(t *testing.T) {
	t.Setenv(recruitDeskFlag, "1")
	t.Setenv("L2SOLO_BARTZ_PARTY", "1")
	w := bartzPartyWorld()
	w.g.server.ID = 1
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	w.g.geo = geo
	for i, class := range []int32{4, 4, 4, 5} {
		s := memoryMember(int32(i+4), class, 40)
		s.user = fmt.Sprintf("w1_starter_%d", i+4)
		s.worldBot, s.inside, s.game = true, true, w.g
		s.selected.OwnerName, s.selected.Name = s.user, fmt.Sprintf("Guard%d", i)
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = spawnX, spawnY, spawnZ
		s.stream = &stream{Conn: &packetSink{}}
		s.enter()
		if i < 3 {
			t.Cleanup(s.leave)
		}
		w.members = append(w.members, s)
		w.ids = append(w.ids, trioID{class: class})
	}
	now := time.Now()
	w.organize()
	if len(w.parties) != 2 || w.parties[0].members[0] != w.members[3] || !w.parties[0].assemble(now) {
		t.Fatal("specialist not selected")
	}
	w.members[3].leave()
	w.members, w.ids = w.members[:3], w.ids[:3]
	w.organize()
	if len(w.parties) != 2 || len(w.parties[0].members) != 2 || len(w.parties[1].members) != 1 {
		t.Fatal("no vacancy")
	}
	w.recruitHunters(now, nil)
	w.organize()
	if len(w.parties) != 1 || len(w.parties[0].members) != 3 || w.members[0].actor.roster() != w.members[2].actor.roster() {
		t.Fatal("reserve not retained")
	}
}

func testBartzRecruitDeskStorage(t *testing.T, g *Game) {
	runDeskStorage(t, g, false)
}

func runDeskStorage(t *testing.T, g *Game, journey bool) {
	t.Helper()
	player := guildStoragePlayers(t, g)
	t.Setenv(guildRecruitFlag, "")
	t.Setenv(recruitDeskFlag, "")
	a := player("w1_starter_4", "Warden", true, "")
	defer a.leave()
	b := player("w1_starter_5", "Herald", true, "")
	defer b.leave()
	c := player("w1_starter_6", "Scout", true, "")
	defer c.leave()
	at := position(a.selected)
	// As in refresh, the last admitted slot leaves first. The ordinary
	// specialist preference puts the paladin at the head of the first trio.
	t.Setenv("L2SOLO_BARTZ_PARTY", "1")
	paladin := g.classes[0]
	paladin.class = 5
	g.classes[5] = paladin
	g.kits[5] = json.RawMessage("[]")
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := g.db.ExecContext(ctx, "INSERT INTO player_accounts(username,password_hash) VALUES ('w1_starter_7','ordinary')")
	must(err)
	var id int32
	must(g.db.QueryRowContext(ctx, `INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
	VALUES ('w1_starter_7',0,'Paladin',5,0,0,0,0,$1,$2,$3) RETURNING object_id`, at.x, at.y, at.z).Scan(&id))
	_, err = g.db.ExecContext(ctx, "INSERT INTO interlude_bags(character_id) VALUES ($1)", id)
	must(err)
	d := &play{ctx: ctx, game: g, user: "w1_starter_7", worldBot: true, stream: &stream{Conn: &packetSink{}}}
	must(d.list(ctx))
	must(d.process(ctx, packet{13}.ints(0)))
	must(d.process(ctx, packet{3}))
	d.publishPeer()
	w := worldTrio{g: g, members: []*play{a, b, c, d}}
	for _, s := range w.members {
		w.ids = append(w.ids, trioID{user: s.user, name: s.actor.name, id: s.actor.id, class: s.selected.ClassID})
	}
	now := time.Now()
	w.organize()
	if len(w.parties) != 2 || len(w.parties[0].members) != 3 || w.parties[0].members[0] != d || w.parties[1].members[0] != c || !w.parties[0].assemble(now) {
		t.Fatal("expected paladin in first group")
	}
	must(w.trim(3))
	w.organize()
	if len(w.parties) != 2 || len(w.parties[0].members) != 2 || len(w.parties[1].members) != 1 {
		t.Fatal("vacancy lost during refresh")
	}
	duo := w.parties[0]
	if err := w.partyTick(now); err != nil {
		t.Fatal(err)
	}
	before := a.actor.roster()
	if before == nil || len(before.members) != 2 || c.actor.roster() != nil || c.actor.pendingInvite.Load() {
		t.Fatal("invalid baseline")
	}
	t.Setenv(recruitDeskFlag, "1")
	if journey {
		checkJourneyHunt(t, &w, now, before)
		return
	}
	if err := w.partyTick(now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	r := c.actor.roster()
	if r == nil || r != a.actor.roster() || r != b.actor.roster() || len(r.members) != 3 || r.members[0] != a.actor || r.members[2] != c.actor || r.mode != before.mode || r.cursor != before.cursor || len(w.parties) != 1 || len(duo.members) != 3 || c.actor.pendingInvite.Load() {
		t.Fatal("expected one intact CT0 trio")
	}
	var count int
	if err := g.db.QueryRowContext(t.Context(), "SELECT count(*) FROM interlude_characters WHERE object_id IN ($1,$2,$3) AND xp=0 AND sp=300000", a.actor.id, b.actor.id, c.actor.id).Scan(&count); err != nil || count != 3 {
		t.Fatal("unexpected XP/SP", count, err)
	}
}
