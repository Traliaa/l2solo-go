package interlude

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"
)

func meetupSettings(t *testing.T) {
	t.Helper()
	for _, name := range []string{"L2SOLO_BARTZ_MEETUPS", "L2SOLO_BARTZ_MEMORY", "L2SOLO_BARTZ_PARTY"} {
		t.Setenv(name, "1")
	}
	t.Setenv("L2SOLO_BARTZ_CLAN", "")
}

func meetupFixture(t *testing.T) (*worldTrio, []*play) {
	t.Helper()
	meetupSettings(t)
	w := bartzPartyWorld()
	w.g.server.ID = 1
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	w.g.geo = geo
	w.initNotebook()
	var all []*play
	for i, class := range []int32{5, 11, 15, 15, 5, 11} {
		s := memoryMember(int32(i+4), class, 40)
		s.worldBot, s.inside, s.game = true, true, w.g
		s.user = fmt.Sprintf("w1_starter_%d", i+4)
		s.selected.OwnerName, s.selected.Name = s.user, fmt.Sprintf("Hunter%d", i)
		s.stream = &stream{Conn: &packetSink{}}
		s.enter()
		t.Cleanup(s.leave)
		all = append(all, s)
	}
	return &w, all
}

func meetupExperience(t *testing.T, w *worldTrio, team []*play, finish func()) {
	t.Helper()
	now := time.Now()
	n := &npc{data: &npcData{Type: "Monster"}, hp: 100}
	n.data.Reward.XP = 10
	p := &huntingParty{members: team, focus: n}
	if !p.assemble(now) {
		t.Fatal("failed to assemble")
	}
	w.observeBartzPull(p, now)
	if finish != nil {
		finish()
	}
	n.hp = 0
	for _, s := range team {
		s.selected.Xp++
	}
	w.observeBartzPull(p, now.Add(time.Second))
	r := team[0].actor.roster()
	if !w.g.partyRequest(r.members[0], packet{0x2b}, now) {
		t.Fatal("failed to disband")
	}
}

func TestBartzMeetupsChoice(t *testing.T) {
	for _, name := range []string{"linked", "retained pair", "leader decides", "tie", "reverse", "handoff", "negative", "unknown", "flag", "memory", "world", "qa", "guest", "invite", "cast", "combat", "old session", "busy", "band", "specialist", "clan", "protected", "same id"} {
		t.Run(name, func(t *testing.T) {
			w, all := meetupFixture(t)
			lead, mate, first, known := all[0], all[1], all[2], all[3]
			a, b, c, d := lead.actor, mate.actor, first.actor, known.actor
			success := bartzOutcome{kills: 1, shared: 1}
			team := []*play{mate, known}
			var finish func()
			switch name {
			case "reverse":
				team = []*play{known, mate}
			case "handoff":
				finish = func() {
					if !w.g.partyRequest(b, packet{0xd0}.short(4).text(d.name), time.Now()) {
						t.Fatal("failed handoff")
					}
				}
			}
			meetupExperience(t, w, team, finish)
			if w.memory.score(b.id, d.id) <= 0 || w.memory.score(d.id, b.id) <= 0 {
				t.Fatal("ordinary memory missing")
			}
			want := first
			var previous []*huntingParty
			switch name {
			case "linked":
				want = known
			case "retained pair":
				p := &huntingParty{members: all[:2:2]}
				if !p.assemble(time.Now()) {
					t.Fatal("existing pair")
				}
				previous = []*huntingParty{p}
				want = known
			case "leader decides":
				w.memory.learn(a.id, c.id, success)
			case "tie":
				meetupExperience(t, w, []*play{mate, first}, nil)
			case "negative":
				w.memory.learn(b.id, d.id, bartzOutcome{died: true})
			case "unknown":
				w.meetups = nil
			case "flag":
				t.Setenv("L2SOLO_BARTZ_MEETUPS", "")
			case "memory":
				t.Setenv("L2SOLO_BARTZ_MEMORY", "")
			case "world":
				w.g.server.ID = 2
			case "qa":
				known.qaPilot = true
			case "guest":
				known.worldBot = false
			case "invite":
				if !w.g.partyRequest(all[4].actor, packet{0x29}.text(d.name).ints(3), time.Now()) {
					t.Fatal("invitation")
				}
			case "cast":
				known.pending = []impact{{}}
			case "combat":
				known.auto = &npc{}
			case "old session":
				known.leave()
				known.inside = true
				known.enter()
			case "busy":
				p := &huntingParty{members: []*play{all[4], known}}
				if !p.assemble(time.Now()) {
					t.Fatal("other roster")
				}
			case "band":
				known.actor.here.Store(&presence{level: 47})
			case "specialist":
				first.selected.ClassID = 16
			case "clan":
				t.Setenv("L2SOLO_BARTZ_CLAN", "1")
				a.clan = clanRecord{id: a.id, leader: true, name: "Wolf"}
				c.clan = clanRecord{id: a.id, name: "Wolf"}
			case "protected":
				// PARTY would split the protected trio before the tie-break.
				t.Setenv("L2SOLO_BARTZ_PARTY", "0")
				mate.user = "world1_trio_2"
			case "same id":
				known.selected.ObjectID = mate.selected.ObjectID
			}
			w.formTeams(point{}, all, previous)
			if !slices.Equal(w.parties[0].members, []*play{lead, mate, want}) {
				t.Fatal("unexpected third hunter", w.parties[0].members[2].user)
			}
			if name == "invite" && !d.pendingInvite.Load() {
				t.Fatal("invitation lost")
			}
		})
	}
}

// TestWorldOneTrio has already checked the temporary cluster. Let a
// two-bot party earn real CT0 XP before forming two new three-bot rosters.
func testBartzMeetupsStorage(t *testing.T, g *Game) {
	runMeetupDuoStorage(t, g, checkMeetupTeams)
}

func runMeetupDuoStorage(t *testing.T, g *Game, check func(*testing.T, *worldTrio)) {
	t.Helper()
	meetupSettings(t)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	c := g.classes[0]
	c.pAtk, c.pDef, c.pSpeed, c.reach = 100, 100, 450, 100
	g.classes[0] = c
	g.kits = map[int32]json.RawMessage{0: json.RawMessage("[]")}
	mixedTemplates(g, c)
	g.npcs = cells{}
	w := worldTrio{g: g}
	w.initNotebook()
	at := point{-71354, 258267, -3104}
	for i, class := range []int32{0, 11, 15, 15, 0, 11} {
		user := fmt.Sprintf("w1_starter_%d", i+4)
		_, err := g.db.ExecContext(ctx, "INSERT INTO player_accounts(username,password_hash) VALUES ($1,'ordinary')", user)
		must(err)
		var id int32
		must(g.db.QueryRowContext(ctx, `INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
 VALUES ($1,0,$2,$3,0,0,0,0,$4,$5,$6) RETURNING object_id`, user, fmt.Sprintf("Meetup%d", i), class, at.x, at.y, at.z).Scan(&id))
		_, err = g.db.ExecContext(ctx, "INSERT INTO interlude_bags(character_id) VALUES ($1)", id)
		must(err)
		s := &play{ctx: ctx, game: g, user: user, worldBot: true, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		defer s.leave()
		s.publishPeer()
		w.members = append(w.members, s)
	}
	mate, known := w.members[1], w.members[3]
	duo := &huntingParty{members: []*play{mate, known}, home: at, origin: at}
	now := time.Now().Add(-time.Minute)
	if !duo.assemble(now) {
		t.Fatal("initial duo")
	}
	n := &npc{id: 810055, point: at, hp: 120, maxHP: 120, respawn: time.Hour, data: &npcData{ID: 20001, Type: "Monster", Level: 1}}
	n.x += 45
	n.data.Stats.Defence.Physical, n.data.Stats.Defence.Magic = 50, 50
	n.data.Reward.XP, n.data.Reward.SP = 100, 10
	n.data.Stats.Attack.Power, n.data.Stats.Attack.Speed, n.data.Stats.Attack.Reach = 2, 500, 90
	g.mobiles = append(g.mobiles, n)
	g.npcs[cellID(n.point)] = []*npc{n}
	for range 200 {
		now = now.Add(100 * time.Millisecond)
		w.beginHunts()
		must(w.hunt(duo, now))
		if n.hp == 0 && duo.focus == nil && mate.auto == nil && known.auto == nil && len(mate.pending)+len(known.pending) == 0 {
			break
		}
	}
	if !w.meetupLinked(mate.actor, known.actor) || w.meetupLinked(known.actor, mate.actor) {
		t.Fatal("missing directed leader outcome", n.hp, w.memory)
	}
	for _, s := range duo.members {
		var xp int64
		must(g.db.QueryRowContext(ctx, "SELECT xp FROM interlude_characters WHERE object_id=$1", s.actor.id).Scan(&xp))
		if xp <= 0 {
			t.Fatal("no durable shared XP")
		}
	}
	if !g.partyRequest(mate.actor, packet{0x2b}, now) {
		t.Fatal("cannot disband")
	}
	check(t, &w)
}

func checkMeetupTeams(t *testing.T, w *worldTrio) {
	t.Helper()
	at := position(w.members[0].selected)
	w.formTeams(at, w.members, nil)
	if len(w.parties) != 2 {
		t.Fatal("expected two trios")
	}
	for i, ids := range [2][3]int{{0, 1, 3}, {4, 5, 2}} {
		p := w.parties[i]
		if !p.assemble(time.Now()) {
			t.Fatal("assembly", i)
		}
		r := p.members[0].actor.roster()
		if r == nil || len(r.members) != 3 {
			t.Fatal("roster", i)
		}
		for j, id := range ids {
			if r.members[j] != w.members[id].actor {
				t.Fatal("wrong member", i, j, r.members[j].name)
			}
		}
	}
	t.Log("real shared XP and former leader evidence selected the third hunter in two CT0 rosters")
}
