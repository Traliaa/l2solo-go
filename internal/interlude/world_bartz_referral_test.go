package interlude

import (
	"strings"
	"testing"
	"time"
	"weak"
)

func referralSettings(t *testing.T) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_CHAT", "1")
	t.Setenv("L2SOLO_BARTZ_REFERRAL", "1")
}

func referralFixture(t *testing.T) (*worldTrio, []*play, *play) {
	t.Helper()
	w, all := meetupFixture(t)
	referralSettings(t)
	t.Setenv("L2SOLO_BARTZ_MEETUPS", "")
	meetupExperience(t, w, all[:3], nil)
	for _, s := range all {
		s.publishPeer()
	}
	h := &play{game: w.g, life: life{actor: &participant{id: 101, name: "Hero"}}}
	h.actor.here.Store(&presence{level: 40})
	h.joinChat()
	return w, all, h
}

func assertReferral(t *testing.T, s, h *play, want string) {
	t.Helper()
	if len(h.inbox) != 1 {
		t.Fatal("expected one private answer", len(h.inbox))
	}
	msg := <-h.inbox
	if len(msg) < 9 || msg[0] != 0x4a || le.Uint32(msg[1:]) != uint32(s.actor.id) || le.Uint32(msg[5:]) != 2 {
		t.Fatal("wrong sender or channel")
	}
	name, rest := readText(msg[9:], 32)
	line, tail := readText(rest, 105)
	if name != s.actor.name || tail == nil || !strings.Contains(line, want) || strings.Contains(line, "w1_starter") ||
		h.actor.pendingInvite.Load() || h.actor.roster() != nil || s.actor.pendingInvite.Load() {
		t.Fatal("unexpected referral", line, want)
	}
}

func TestBartzReferralPrivate(t *testing.T) {
	w, all, h := referralFixture(t)
	s := all[0]
	h.actor.here.Store(&presence{level: 46})
	if len(w.meetups) != 0 {
		t.Fatal("enabled meetup selection")
	}
	for _, text := range []string{"Кого позвать?", "кого  посоветуешь!"} {
		s.bartzReplyAfter = time.Time{}
		msg := packet{0x4a}.ints(h.actor.id, 2).text(h.actor.name).text(text)
		s.hearQuestion(msg)
		assertReferral(t, s, h, "Hunter1 (ур. 40)")
		before := s.bartzReplyAfter
		s.hearQuestion(msg)
		if before.IsZero() || before != s.bartzReplyAfter || len(h.inbox) != 0 {
			t.Fatal("repeated reply")
		}
	}
}

func TestBartzReferralNeutral(t *testing.T) {
	for _, name := range []string{"new session", "offline", "not a hunter", "dead", "group", "invite", "combat", "cast", "shop", "too far", "unknown", "negative", "self"} {
		t.Run(name, func(t *testing.T) {
			w, all, h := referralFixture(t)
			s, b, c := all[0], all[1], all[2]
			c.actor.pendingInvite.Store(true)
			now := time.Now()
			switch name {
			case "new session":
				b.leave()
				b.inside = true
				b.enter()
				b.publishPeer()
			case "offline":
				b.actor.here.Store(nil)
			case "not a hunter":
				b.actor.worldHunter = false
			case "dead":
				b.health = 0
				b.publishPeer()
			case "group":
				p := &huntingParty{members: []*play{b, all[4]}}
				if !p.assemble(now) {
					t.Fatal("assembly")
				}
			case "invite":
				if !w.g.partyRequest(all[4].actor, packet{0x29}.text(b.actor.name).ints(3), now) {
					t.Fatal("invite")
				}
			case "combat":
				b.auto = &npc{}
				b.publishPeer()
			case "cast":
				b.pending = []impact{{}}
				b.publishPeer()
			case "shop":
				b.managing = true
				b.publishPeer()
			case "too far":
				h.actor.here.Store(&presence{level: 47})
			case "unknown":
				s.referrals = nil
			case "negative":
				s.referrals[0].score = -1
			case "self":
				s.referrals[0].peer = weak.Make(s.actor)
			}
			s.hearQuestion(packet{0x4a}.ints(101, 2).text("Hero").text("кого позвать"))
			assertReferral(t, s, h, "никого")
			if name == "invite" && !b.actor.pendingInvite.Load() {
				t.Fatal("changed invitation")
			}
		})
	}
}

func TestBartzReferralReject(t *testing.T) {
	for _, name := range []string{"disabled", "world", "channel", "qa", "seller", "name", "id", "offline", "bot", "stale", "overflow"} {
		t.Run(name, func(t *testing.T) {
			w, all, h := referralFixture(t)
			s := all[0]
			id, from, channel := h.actor.id, h.actor.name, int32(2)
			switch name {
			case "disabled":
				t.Setenv("L2SOLO_BARTZ_REFERRAL", "")
			case "world":
				w.g.server.ID = 2
			case "channel":
				channel = 0
			case "qa":
				s.qaPilot = true
			case "seller":
				s.store = &privateStore{}
			case "name":
				from = "Other"
			case "id":
				id++
			case "offline":
				h.actor.here.Store(nil)
			case "bot":
				h.actor.mapBot = true
			case "overflow":
				for len(h.inbox) < cap(h.inbox) {
					h.inbox <- packet{0}
				}
			}
			n := len(h.inbox)
			if name == "stale" {
				s.bartzReferralReply(botQuestion{bot: s.actor, player: &participant{id: id, name: from}, text: "кого позвать", at: time.Now()}, id, from)
			} else {
				s.hearQuestion(packet{0x4a}.ints(id, channel).text(from).text(s.actor.name + ", кого позвать?"))
			}
			if len(h.inbox) != n || !s.bartzReplyAfter.IsZero() || h.actor.roster() != nil || h.actor.pendingInvite.Load() {
				t.Fatal("side effect on refusal")
			}
		})
	}
}

func testBartzReferralStorage(t *testing.T, g *Game) {
	t.Helper()
	referralSettings(t)
	runMeetupDuoStorage(t, g, func(t *testing.T, w *worldTrio) {
		s, b := w.members[1], w.members[3]
		s.publishPeer()
		b.publishPeer()
		ctx := t.Context()
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		_, err := g.db.ExecContext(ctx, "INSERT INTO player_accounts(username,password_hash) VALUES ('observer','ordinary')")
		must(err)
		var id int32
		must(g.db.QueryRowContext(ctx, `INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
 VALUES ('observer',0,'Visitor',0,0,0,0,0,-71354,258267,-3104) RETURNING object_id`).Scan(&id))
		_, err = g.db.ExecContext(ctx, "INSERT INTO interlude_bags(character_id) VALUES ($1)", id)
		must(err)
		h := &play{ctx: ctx, game: g, user: "observer", stream: &stream{Conn: &packetSink{}}}
		must(h.list(ctx))
		must(h.process(ctx, packet{13}.ints(0)))
		must(h.process(ctx, packet{3}))
		defer h.leave()
		h.publishPeer()
		must(h.process(ctx, packet{0x38}.text("Кого посоветуешь?").ints(2).text(s.actor.name)))
		must(s.socialTick())
		assertReferral(t, s, h, b.actor.name+" (ур. 1)")
		if b.actor.roster() != nil || b.actor.pendingInvite.Load() {
			t.Fatal("unexpected recruitment")
		}
		t.Log("CT0 private recommendation followed real shared XP with no invitation")
	})
}
