package interlude

import (
	"bytes"
	"testing"
	"time"
)

func TestBartzClanInterestWords(t *testing.T) {
	for _, text := range []string{" ИЩЕШЬ  клан? ", "вступишь в наш клан", "нужен клан?", "пойдёшь к нам в клан?", "хочешь в мой клан", "хочешь вступить в клан?"} {
		if !clanInterestQuestion(text) {
			t.Fatal(text)
		}
	}
	for _, text := range []string{"вступай в наш клан", "приглашаю в клан", "набор на марку", "принимаю", "ищешь клан или пати", "ищешь клан? вступай", "вступишь в академию"} {
		if clanInterestQuestion(text) {
			t.Fatal(text)
		}
	}
}

func interestFixture(t *testing.T) (*play, botQuestion) {
	t.Helper()
	t.Setenv(clanInterestFlag, "1")
	t.Setenv(bartzPromiseFlag, "1")
	b, _ := clanGrowthFixture(t)
	b.actor.clan = clanRecord{}
	h := &participant{id: 77, name: "Leader", owner: "leader", clan: clanRecord{id: 77, name: "Hunters", leader: true, rank: 2}}
	h.here.Store(&presence{})
	h.view.Store(&peerView{})
	b.game.chat[h] = make(chan packet, 1)
	return b, botQuestion{bot: b.actor, player: h, text: "ищешь клан?", at: time.Now()}
}

func TestBartzClanInterestStatus(t *testing.T) {
	for _, why := range []string{"leader", "owner", "rank", "stale clan", "sender bot", "sender dead", "leader relog", "bot relog", "party channel", "busy", "invite", "membership", "trade", "shop", "death", "qa", "wrong account", "cooldown", "promise"} {
		t.Run(why, func(t *testing.T) {
			b, q := interestFixture(t)
			g, h := b.game, q.player
			g.mu.Lock()
			defer g.mu.Unlock()
			c := h.clan
			if !b.clanInterestValidLocked(q, c) {
				t.Fatal("valid leader")
			}
			switch why {
			case "leader":
				h.clan.leader = false
				c = h.clan
			case "owner":
				h.owner = b.user
			case "rank":
				h.clan.rank = 9
				c = h.clan
			case "stale clan":
				h.clan.name = "Another"
			case "sender bot":
				h.mapBot = true
			case "sender dead":
				h.view.Store(&peerView{dead: true})
			case "leader relog":
				delete(g.chat, h)
				fresh := &participant{id: h.id, name: h.name, owner: h.owner, clan: c}
				fresh.here.Store(&presence{})
				fresh.view.Store(&peerView{})
				g.chat[fresh] = make(chan packet, 1)
				newQ := q
				newQ.player = fresh
				if !b.clanInterestValidLocked(newQ, c) {
					t.Fatal("new request by new session")
				}
			case "bot relog":
				delete(g.chat, q.bot)
			case "party channel":
				q.group = &partyRoster{}
			case "busy":
				q.bot.pendingInvite.Store(true)
			case "invite":
				q.bot.clanInvite = clanInvitation{until: q.at.Add(time.Second)}
			case "membership":
				q.bot.clan = c
			case "trade":
				q.bot.deal = &tradeEnd{}
			case "shop":
				b.store = &privateStore{mode: 1}
			case "death":
				b.health = 0
			case "qa":
				b.qaPilot = true
			case "wrong account":
				b.user = "other"
			case "cooldown":
				b.bartzReplyAfter = q.at.Add(time.Second)
			case "promise":
				g.promiseGuildHelpLocked(q.bot, h, q.at)
				if !b.clanInterestValidLocked(q, c) {
					t.Fatal("promise holder rejected")
				}
				other := &participant{id: 88, name: "Rival", owner: "rival", clan: clanRecord{id: 88, name: "Rivals", leader: true}}
				other.here.Store(&presence{})
				other.view.Store(&peerView{})
				g.chat[other] = make(chan packet, 1)
				q.player = other
				c = other.clan
				later := q
				later.at = later.at.Add(time.Minute)
				if !b.clanInterestValidLocked(later, c) {
					t.Fatal("expired promise")
				}
				g.promiseGuildHelpLocked(q.bot, h, q.at)
			}
			if b.clanInterestValidLocked(q, c) {
				t.Fatal("unexpected permission")
			}
		})
	}
}

func TestBartzClanInterestGate(t *testing.T) {
	b, q := interestFixture(t)
	h := q.player
	ask := func() bool { return b.bartzClanInterestReply(q, h.id, h.name) }
	if !ask() || !b.bartzReplyAfter.IsZero() || len(b.game.chat[h]) != 0 {
		t.Fatal("DB unavailable must fail closed")
	}
	b.game.server.ID = 2
	if ask() {
		t.Fatal("world")
	}
	b.game.server.ID = 1
	t.Setenv(clanInterestFlag, "")
	if ask() {
		t.Fatal("flag")
	}
}

// Isolated TestWorldOneTrio database. Exercise private routing, stale database
// membership and a real GuildRecruit promise rather than a prefilled lock.
func testBartzInterestStorage(t *testing.T, g *Game) {
	t.Helper()
	t.Setenv(clanInterestFlag, "1")
	t.Setenv(bartzPromiseFlag, "1")
	t.Setenv("L2SOLO_BARTZ_CHAT", "1")
	makePlayer := guildStoragePlayers(t, g)
	h := makePlayer("interest_owner", "Founder", false, "Hunters")
	defer h.leave()
	x := makePlayer("interest_rival", "Rival", false, "Rivals")
	defer x.leave()
	b := makePlayer("w1_starter_4", "Volunteer", true, "")
	defer b.leave()
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	pm := packet{0x4a}.ints(b.actor.id, 2).text(b.actor.name).text(clanInterestReply)
	ask := func(s *play, text string, want bool) {
		t.Helper()
		before := b.bartzReplyAfter
		sink := s.Conn.(*packetSink)
		start := sink.buf.Len()
		must(s.process(ctx, packet{0x38}.text(text).ints(2).text(b.actor.name)))
		must(b.socialTick())
		must(s.socialTick())
		expected := 0
		if want {
			expected = 1
		}
		if bytes.Count(sink.buf.Bytes()[start:], pm) != expected || want == b.bartzReplyAfter.Equal(before) || b.actor.clanInvite.clan || b.actor.clan.id != 0 {
			t.Fatal("interest response", s.user, want)
		}
	}
	_, err := g.db.ExecContext(ctx, "DELETE FROM interlude_members WHERE member=$1", x.actor.id)
	must(err)
	ask(x, "Ищешь клан?", false)
	_, err = g.db.ExecContext(ctx, "INSERT INTO interlude_members(member,clan) VALUES($1,$1)", x.actor.id)
	must(err)
	ask(x, "Ищешь клан?", true)
	if len(g.guildPromises) != 0 || len(g.guildRecruitAfter) != 0 {
		t.Fatal("interest reserved a slot or search")
	}
	ask(x, "Ищешь клан?", false)
	b.bartzReplyAfter = time.Time{}
	must(h.process(ctx, packet{0x38}.text("набор на марку").ints(4)))
	must(h.socialTick())
	promise := g.guildPromises[b.actor.id]
	if promise.requester != h.actor {
		t.Fatal("missing promise")
	}
	ask(x, "вступишь в наш клан?", false)
	ask(h, "вступишь в наш клан?", true)
	if promise != g.guildPromises[b.actor.id] || len(g.guildRecruitAfter) != 2 || !g.guildRecruitAfter[b.actor.id].Equal(promise.until) || b.count(1419) != 1 {
		t.Fatal("promise or items changed")
	}
	var ok bool
	must(g.db.QueryRowContext(ctx, `SELECT NOT EXISTS(SELECT FROM interlude_members WHERE member=$1)
 AND (SELECT count(*) FROM interlude_members WHERE clan IN ($2,$3))=2`, b.actor.id, h.actor.id, x.actor.id).Scan(&ok))
	if !ok {
		t.Fatal("membership changed")
	}
	t.Log("verified leader-only interest PM, stale roster refusal, shared reply limit and unchanged prior promise")
}
