package interlude

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"
)

func TestBartzGuildRecruitCooldown(t *testing.T) {
	t.Setenv(guildRecruitFlag, "1")
	if (*Game)(nil).bartzGuildRecruitEnabled() {
		t.Fatal("missing game")
	}
	g := &Game{}
	now := time.Now()
	if !g.beginGuildSearchLocked(1, now) || g.beginGuildSearchLocked(1, now.Add(59*time.Second)) {
		t.Fatal("minute cooldown")
	}
	g.guildRecruitAfter[2] = now.Add(2 * time.Minute)
	if !g.beginGuildSearchLocked(3, now.Add(time.Minute)) || len(g.guildRecruitAfter) != 2 || !g.guildRecruitAfter[1].IsZero() {
		t.Fatal("expiry")
	}
}

func TestBartzGuildRecruitScore(t *testing.T) {
	for _, tc := range []struct {
		level, class int32
		mark, ok     bool
	}{
		{55, 4, false, false}, {56, 4, false, true}, {68, 4, false, true}, {69, 4, false, false}, {62, 16, false, false}, {62, 97, false, false}, {1, 15, true, true}, {0, 4, true, false},
	} {
		if _, ok := guildCandidateScore(tc.level, tc.class, tc.mark, 0); ok != tc.ok {
			t.Fatal(tc)
		}
	}
	near, _ := guildCandidateScore(62, 4, false, 1800)
	far, _ := guildCandidateScore(62, 4, false, 1801)
	mark, _ := guildCandidateScore(1, 4, true, 3000)
	if near-far != 15 || mark <= near {
		t.Fatal("priority")
	}
	if !guildRecruitQuestion(" Набор на  Марку? ") || guildRecruitQuestion("набор на осаду") || guildRecruitQuestion("марка") {
		t.Fatal("scope")
	}
}

func guildRecruitFixture(t *testing.T) (*play, *play, *play) {
	t.Helper()
	t.Setenv(guildRecruitFlag, "1")
	b, h, x := bartzClanFixture(t)
	h.inside = true
	h.actor.clan = clanRecord{id: h.actor.id, name: "Wolf", leader: true, rank: 2}
	h.game.nobleSkills = []skillDefinition{{ID: 1323}}
	h.game.guildRecruitAfter = make(map[int32]time.Time)
	for _, s := range []*play{b, x} {
		s.actor.clan = clanRecord{}
		s.actor.owner = "w1_starter_4"
		s.actor.mapBot, s.actor.worldHunter = true, true
		s.actor.view.Store(&peerView{guildVolunteer: true, peerLook: peerLook{class: 4}})
		s.actor.here.Store(&presence{level: 62})
	}
	return h, b, x
}

func TestBartzGuildRecruitRefuse(t *testing.T) {
	for _, reason := range []string{"off", "world", "leader", "changed", "rank", "stale", "owned", "clan", "guest", "invite", "party", "room", "trade", "shop", "death", "attack", "class", "cooldown"} {
		t.Run(reason, func(t *testing.T) {
			h, b, _ := guildRecruitFixture(t)
			g, a := h.game, b.actor
			c := h.actor.clan
			now := time.Now()
			switch reason {
			case "off":
				t.Setenv(guildRecruitFlag, "")
			case "world":
				g.server.ID = 2
			case "leader":
				h.actor.clan.leader = false
			case "changed":
				h.actor.clan.name = "Other"
			case "rank":
				h.actor.clan.rank = 1
				c = h.actor.clan
			case "stale":
				h.selected.Name = "Stale"
			case "owned":
				h.bags = map[int32]bag{h.actor.id: {peerPiece(h, 1419, 611, 1)}}
			case "clan":
				a.clan = clanRecord{id: 50, name: "Other"}
			case "guest":
				a.mapBot = false
			case "invite":
				a.clanInvite = clanInvitation{clan: true, until: now.Add(time.Minute)}
			case "party":
				a.party.Store(&partyRoster{members: []*participant{a}})
			case "room":
				a.inRoom.Store(true)
			case "trade":
				a.deal = &tradeEnd{}
			case "shop":
				a.view.Store(&peerView{guildVolunteer: true, peerLook: peerLook{class: 4, store: &privateStore{}}})
			case "death":
				a.view.Store(&peerView{guildVolunteer: true, dead: true, peerLook: peerLook{class: 4}})
			case "attack":
				a.offenseUntil.Store(now.Add(time.Second).UnixNano())
			case "class":
				a.view.Store(&peerView{guildVolunteer: true, peerLook: peerLook{class: 5}})
			case "cooldown":
				g.guildRecruitAfter[a.id] = now.Add(time.Second)
			}
			if h.guildReplyLocked(c, []guildVolunteer{{actor: a, class: 4}}, now) || len(h.inbox) != 0 {
				t.Fatal("unexpected volunteer")
			}
		})
	}
}

func TestBartzGuildRecruitOnePrivateReply(t *testing.T) {
	h, b, x := guildRecruitFixture(t)
	now := time.Now()
	if !h.guildReplyLocked(h.actor.clan, []guildVolunteer{{actor: x.actor, class: 4}, {actor: b.actor, class: 4, mark: true}}, now) {
		t.Fatal("no reply")
	}
	want := packet{0x4a}.ints(b.actor.id, 2).text(b.actor.name).text(guildRecruitReply)
	if len(h.inbox) != 1 || !bytes.Equal(<-h.inbox, want) || len(b.inbox)+len(x.inbox) != 0 || b.actor.clanInvite.clan || b.actor.clan.id != 0 {
		t.Fatal("not a private response")
	}
}

// Only called from TestWorldOneTrio on the isolated PostgreSQL cluster.
func guildStoragePlayers(t *testing.T, g *Game) func(string, string, bool, string) *play {
	t.Helper()
	t.Setenv(guildRecruitFlag, "1")
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := g.db.ExecContext(ctx, query, args...)
		must(err)
	}
	g.kits = map[int32]json.RawMessage{0: json.RawMessage("[]")}
	g.npcs = cells{}
	g.defs = itemDefs{1419: {slot: -1, stackable: true}}
	g.nobleSkills = []skillDefinition{{ID: 1323}}
	return func(user, name string, bot bool, clan string) *play {
		t.Helper()
		exec("INSERT INTO player_accounts(username,password_hash) VALUES ($1,'ordinary')", user)
		var id int32
		must(g.db.QueryRowContext(ctx, `INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z,xp,sp)
 VALUES ($1,0,$2,0,0,0,0,0,-71354,258267,-3104,0,300000) RETURNING object_id`, user, name).Scan(&id))
		exec("INSERT INTO interlude_bags(character_id) VALUES ($1)", id)
		if clan == "" {
			exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,1419,1)", id)
		} else {
			exec("INSERT INTO interlude_clans(leader,name,rank) VALUES ($1,$2,2)", id, clan)
			exec("INSERT INTO interlude_members(member,clan) VALUES($1,$1)", id)
		}
		s := &play{ctx: ctx, game: g, user: user, worldBot: bot, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		s.publishPeer()
		return s
	}
}

func testBartzRecruitStorage(t *testing.T, g *Game) {
	t.Helper()
	makePlayer := guildStoragePlayers(t, g)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(query string, args ...any) {
		t.Helper()
		_, err := g.db.ExecContext(ctx, query, args...)
		must(err)
	}
	h := makePlayer("recruit_test", "Founder", false, "Hunters")
	defer h.leave()
	b := makePlayer("w1_starter_4", "Volunteer", true, "")
	defer b.leave()
	now := time.Now()
	want := packet{0x4a}.ints(b.actor.id, 2).text(b.actor.name).text(guildRecruitReply)
	ask := func(after time.Duration, expected int) {
		t.Helper()
		now = now.Add(after)
		h.writes = &pulseWrites{at: now}
		err := h.process(ctx, packet{0x38}.text("набор на марку").ints(4))
		h.writes = nil
		must(err)
		must(h.socialTick())
		if bytes.Count(h.Conn.(*packetSink).buf.Bytes(), want) != expected {
			t.Fatal("wrong response count", expected, g.guildCandidateLocked(b.actor, now), h.guildLeaderLocked(h.actor.clan, now))
		}
	}
	// A stale local bag must not authorize the search.
	exec("INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,1419,1)", h.actor.id)
	ask(0, 0)
	exec("DELETE FROM interlude_items WHERE character_id=$1 AND item_id=1419", h.actor.id)
	ask(time.Minute, 1)
	ask(time.Second, 1)
	var rank, sp, members, mark int32
	must(g.db.QueryRowContext(ctx, `SELECT c.rank,h.sp,(SELECT count(*) FROM interlude_members WHERE clan=c.leader),
 (SELECT quantity FROM interlude_items WHERE character_id=$2 AND item_id=1419)
 FROM interlude_clans c JOIN interlude_characters h ON h.object_id=c.leader WHERE c.leader=$1`, h.actor.id, b.actor.id).Scan(&rank, &sp, &members, &mark))
	if rank != 2 || sp != 300000 || members != 1 || mark != 1 || b.count(1419) != 1 || h.count(1419) != 0 || b.actor.clanInvite.clan || b.actor.clan.id != 0 {
		t.Fatal("unexpected clan or item change", rank, sp, members, mark)
	}
	t.Log("verified leader-only GuildRecruit PM with unchanged membership, item 1419 and SP")
}
