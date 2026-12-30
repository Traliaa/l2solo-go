package interlude

import (
	"bytes"
	"testing"
	"time"
)

func promiseFixture(t *testing.T) (*play, *play, *play, time.Time) {
	t.Helper()
	t.Setenv(bartzPromiseFlag, "1")
	h, b, x := guildRecruitFixture(t)
	x.actor.clan = clanRecord{id: x.actor.id, name: "Rivals", leader: true, rank: 2}
	return h, b, x, time.Now()
}

func promiseReply(h, b *play, now time.Time) bool {
	h.game.mu.Lock()
	defer h.game.mu.Unlock()
	return h.guildReplyLocked(h.actor.clan, []guildVolunteer{{actor: b.actor, class: 4}}, now)
}

func TestBartzPromiseClock(t *testing.T) {
	h, b, x, now := promiseFixture(t)
	g := h.game
	if !promiseReply(h, b, now) || promiseReply(h, b, now.Add(59*time.Second)) {
		t.Fatal("volunteer cooldown")
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	until := now.Add(time.Minute)
	p := g.guildPromises[b.actor.id]
	if p.requester != h.actor || p.volunteer != b.actor || !p.until.Equal(until) || !g.guildRecruitAfter[b.actor.id].Equal(until) {
		t.Fatal("promise identity or clock")
	}
	req := packet{0x24}.ints(b.actor.id, 0)
	if g.socialLocked(x.actor, req, until.Add(-time.Nanosecond)) || len(b.inbox) != 0 || b.actor.clanInvite.clan {
		t.Fatal("premature automated invitation")
	}
	if !g.socialLocked(x.actor, req, until) || len(g.guildPromises) != 0 || b.actor.clanInvite.from != x.actor {
		t.Fatal("expiry")
	}
}

func TestBartzPromisePlayer(t *testing.T) {
	for _, other := range []bool{false, true} {
		h, b, x, now := promiseFixture(t)
		g := h.game
		if !promiseReply(h, b, now) {
			t.Fatal("reply")
		}
		g.mu.Lock()
		sender := h.actor
		if other {
			sender = x.actor
			sender.mapBot = false
			sender.worldHunter = false
		}
		ok := g.socialLocked(sender, packet{0x24}.ints(b.actor.id, 0), now)
		g.mu.Unlock()
		if !ok || b.actor.clanInvite.from != sender || b.actor.clan.id != 0 {
			t.Fatal("normal player invitation")
		}
	}
}

func TestBartzPromiseEligibility(t *testing.T) {
	for _, reason := range []string{"off", "world", "full", "refusal", "bot leaves", "leader leaves", "relogin", "joined", "cleanup", "disabled later"} {
		t.Run(reason, func(t *testing.T) {
			h, b, x, now := promiseFixture(t)
			g := h.game
			switch reason {
			case "off":
				t.Setenv(bartzPromiseFlag, "")
			case "world":
				g.server.ID = 2
			case "full":
				for len(h.inbox) < cap(h.inbox) {
					h.inbox <- packet{1}
				}
			case "refusal":
				b.actor.clan = x.actor.clan
			}
			want := reason != "world" && reason != "full" && reason != "refusal"
			if promiseReply(h, b, now) != want {
				t.Fatal("reply")
			}
			g.mu.Lock()
			defer g.mu.Unlock()
			if !want || reason == "off" {
				if len(g.guildPromises) != 0 {
					t.Fatal("unearned reservation")
				}
				return
			}
			if !g.guildPromisedLocked(b.actor, now) {
				t.Fatal("no promise")
			}
			switch reason {
			case "bot leaves":
				delete(g.chat, b.actor)
			case "leader leaves":
				delete(g.chat, h.actor)
			case "relogin":
				fresh := &participant{id: b.actor.id, mapBot: true, worldHunter: true}
				fresh.here.Store(&presence{})
				g.chat[fresh] = make(chan packet, 1)
				if g.guildPromisedLocked(fresh, now) || !g.guildPromisedLocked(b.actor, now) {
					t.Fatal("session mismatch")
				}
				delete(g.chat, b.actor)
			case "joined":
				b.actor.clan = clanRecord{id: x.actor.id, name: "Rivals"}
			case "cleanup":
				if !g.beginGuildSearchLocked(x.actor.id, now.Add(time.Minute)) || len(g.guildPromises) > 0 {
					t.Fatal("stale promises")
				}
				return
			case "disabled later":
				t.Setenv(bartzPromiseFlag, "")
			}
			if g.guildPromisedLocked(b.actor, now) || reason != "disabled later" && len(g.guildPromises) > 0 || !g.guildRecruitAfter[b.actor.id].Equal(now.Add(time.Minute)) {
				t.Fatal("stale lock or lost cooldown")
			}
		})
	}
}

// Run only in the isolated TestWorldOneTrio database. Both candidates have
// a mark. Only the volunteer who sent a PM must be skipped by the founder.
func testBartzPromiseStorage(t *testing.T, g *Game) {
	t.Helper()
	t.Setenv(bartzPromiseFlag, "1")
	t.Setenv("L2SOLO_BARTZ_CLAN_RECRUIT", "1")
	makePlayer := guildStoragePlayers(t, g)
	h := makePlayer("promise_test", "Founder", false, "Hunters")
	defer h.leave()
	b := makePlayer("w1_starter_4", "Volunteer", true, "")
	defer b.leave()
	x := makePlayer("w1_starter_5", "Alternate", true, "")
	defer x.leave()
	lead := makePlayer("w1_starter_6", "Rival", true, "Rivals")
	defer lead.leave()
	ctx := t.Context()
	if err := h.process(ctx, packet{0x38}.text("набор на марку").ints(4)); err != nil {
		t.Fatal(err)
	}
	if err := h.socialTick(); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	pm := packet{0x4a}.ints(b.actor.id, 2).text(b.actor.name).text(guildRecruitReply)
	if bytes.Count(h.Conn.(*packetSink).buf.Bytes(), pm) != 1 || !g.guildPromised(b.actor, now) || g.guildPromised(x.actor, now) {
		t.Fatal("wrong promise")
	}
	p := &huntingParty{members: []*play{lead, b, x}, home: position(lead.selected)}
	w := worldTrio{g: g, parties: []*huntingParty{p}, members: p.members}
	if !p.assemble(now) {
		t.Fatal("assemble")
	}
	if got, err := w.tryBartzClanRecruit(now); err != nil || got != p || x.actor.clan.id != lead.actor.id || b.actor.clanInvite.clan {
		t.Fatal("automated recruitment", err)
	}
	if err := h.process(ctx, packet{0x24}.ints(b.actor.id, 0)); err != nil {
		t.Fatal(err)
	}
	if b.actor.clanInvite.from != h.actor || b.actor.clan.id != 0 {
		t.Fatal("manual invitation")
	}
	var ok bool
	if err := g.db.QueryRowContext(ctx, `SELECT NOT EXISTS(SELECT FROM interlude_members WHERE member=$1)
 AND EXISTS(SELECT FROM interlude_members WHERE member=$2 AND clan=$3)
 AND (SELECT count(*) FROM interlude_members WHERE clan=$4)=1
 AND (SELECT count(*) FROM interlude_items WHERE character_id IN ($1,$2) AND item_id=1419 AND quantity=1)=2`, b.actor.id, x.actor.id, lead.actor.id, h.actor.id).Scan(&ok); err != nil || !ok {
		t.Fatal("membership or inventory", err)
	}
	t.Log("verified voluntary PM, alternate automated recruitment and manual invitation with both marks intact")
}
