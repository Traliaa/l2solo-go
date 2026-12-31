package interlude

import (
	"strings"
	"testing"
	"time"
)

func pactSettings(t *testing.T) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_PACT", "1")
	t.Setenv("L2SOLO_BARTZ_CHAT", "1")
}

func pactFixture(t *testing.T) (*play, *play, *play) {
	t.Helper()
	pactSettings(t)
	b, h, other := bartzChatFixture()
	b.inside = true
	b.actor.view.Store(&peerView{peerLook: peerLook{class: 5}})
	b.game.restart.grid = map[xy]string{{20, 18}: "giran_castle_town"}
	return b, h, other
}

func invitePact(t *testing.T, b, h *play, at time.Time) *bartzPact {
	t.Helper()
	if !b.game.partyRequest(b.actor, packet{0x29}.text(h.actor.name).ints(3), at) ||
		b.actor.pact == nil || h.actor.invite == nil || len(h.inbox) == 0 || (<-h.inbox)[0] != 0x39 {
		t.Fatal("missing invitation or record")
	}
	return b.actor.pact
}

func pactAnswer(t *testing.T, b, h *play, at time.Time, want string) {
	t.Helper()
	old, inv, r := b.actor.pact, h.actor.invite, h.actor.roster()
	q := botQuestion{bot: b.actor, player: h.actor, text: "О чём договорились?", at: at}
	if !b.bartzReply(q, h.actor.id, h.actor.name, true) {
		t.Fatal("unrecognized question")
	}
	expectBartzChat(t, h, 2, want)
	if h.actor.invite != inv || h.actor.roster() != r || b.actor.pact != old || !b.bartzReplyAfter.Equal(at.Add(1500*time.Millisecond)) {
		t.Fatal("query mutated the party, invitation or record")
	}
}

func TestBartzPactLifecycle(t *testing.T) {
	s, h, other := pactFixture(t)
	g := s.game
	now := time.Now()
	pactAnswer(t, s, h, now, "ещё не договаривались")
	now = now.Add(2 * time.Second)
	p := invitePact(t, s, h, now)
	end := p.until
	pactAnswer(t, s, h, now, "Жду ответа")
	if g.partyRequest(s.actor, packet{0x29}.text(h.actor.name).ints(3), now.Add(time.Second)) || p.until != end || s.actor.pact != p {
		t.Fatal("duplicate invitation extended the record")
	}
	pactAnswer(t, s, other, now.Add(2*time.Second), "ещё не договаривались")
	if !g.partyRequest(h.actor, packet{0x2a}.ints(1), now.Add(3*time.Second)) || !p.joined {
		t.Fatal("no confirmed membership")
	}
	r := h.actor.roster()
	pactAnswer(t, s, h, now.Add(4*time.Second), "в одной пати")
	if r == nil || r.members[0] != s.actor || s.actor.roster() != r {
		t.Fatal("changed leader")
	}
	if !g.partyRequest(h.actor, packet{0x2b}, now.Add(5*time.Second)) {
		t.Fatal("leave")
	}
	g.restart.grid = nil
	pactAnswer(t, s, h, end.Add(-2*time.Second), "Гиран")
	pactAnswer(t, s, h, end, "ещё не договаривались")
	if p.until != end {
		t.Fatal("query moved deadline")
	}
}

func TestBartzPactRefusalAndTimeout(t *testing.T) {
	for _, name := range []string{"declined", "expired", "cleared", "partial", "full party", "lost guest"} {
		t.Run(name, func(t *testing.T) {
			s, h, other := pactFixture(t)
			g := s.game
			now := time.Now()
			p := invitePact(t, s, h, now)
			want := "Сбор отменили"
			switch name {
			case "declined":
				g.partyRequest(h.actor, packet{0x2a}.ints(0), now)
			case "expired":
				pactAnswer(t, s, h, h.actor.invite.until.Add(-1500*time.Millisecond), "Жду ответа")
				now = h.actor.invite.until
			case "cleared":
				g.mu.Lock()
				g.clearInvite(s.actor, true)
				g.mu.Unlock()
			case "partial":
				for len(s.inbox) < cap(s.inbox) {
					s.inbox <- packet{0}
				}
				g.partyRequest(h.actor, packet{0x2a}.ints(1), now)
				want = "в одной пати"
			case "full party":
				r := &partyRoster{members: []*participant{s.actor}}
				for range 8 {
					r.members = append(r.members, &participant{})
				}
				s.actor.party.Store(r)
				g.partyRequest(h.actor, packet{0x2a}.ints(1), now)
			case "lost guest":
				h.actor.party.Store(&partyRoster{members: []*participant{other.actor, h.actor}})
				g.partyRequest(h.actor, packet{0x2a}.ints(1), now)
			}
			pactAnswer(t, s, h, now, want)
			if p.joined != (name == "partial") {
				t.Fatal("false acceptance")
			}
		})
	}
}

func TestBartzPactDelivery(t *testing.T) {
	s, h, _ := pactFixture(t)
	now := time.Now()
	for len(h.inbox) < cap(h.inbox) {
		h.inbox <- packet{0}
	}
	if s.game.partyRequest(s.actor, packet{0x29}.text(h.actor.name).ints(3), now) || s.actor.pact != nil || h.actor.pendingInvite.Load() {
		t.Fatal("undelivered invite remembered")
	}
	ask := func() {
		s.hearQuestion(packet{0x4a}.ints(h.actor.id, 2).text(h.actor.name).text("Помнишь наш кач?"))
	}
	ask()
	if !s.bartzReplyAfter.IsZero() {
		t.Fatal("failed delivery consumed reply limit")
	}
	for len(h.inbox) > 0 {
		<-h.inbox
	}
	ask()
	expectBartzChat(t, h, 2, "ещё не договаривались")
	end := s.bartzReplyAfter
	ask()
	if len(h.inbox) != 0 || s.bartzReplyAfter != end {
		t.Fatal("duplicate response")
	}
}

func TestBartzPactPrivate(t *testing.T) {
	for _, name := range []string{"disabled", "world", "qa", "channel", "bot", "name", "stale", "offline", "bot relog", "guest relog", "another hunter", "other request"} {
		t.Run(name, func(t *testing.T) {
			s, h, _ := pactFixture(t)
			now := time.Now()
			invitePact(t, s, h, now)
			q := botQuestion{bot: s.actor, player: h.actor, text: "Что мы решили?", at: now}
			id, from := h.actor.id, h.actor.name
			private := true
			wantReply := false
			switch name {
			case "disabled":
				t.Setenv("L2SOLO_BARTZ_PACT", "")
			case "world":
				s.game.server.ID = 2
			case "qa":
				s.qaPilot = true
			case "channel":
				private = false
			case "bot":
				h.actor.mapBot = true
			case "name":
				from = "Impostor"
			case "stale":
				q.player = &participant{id: id, name: from}
			case "offline":
				h.actor.here.Store(nil)
			case "guest relog":
				delete(s.game.chat, h.actor)
				h.actor = &participant{id: id, name: from}
				h.actor.here.Store(&presence{})
				h.joinChat()
				q.player = h.actor
				wantReply = true
			case "bot relog", "another hunter":
				if name == "bot relog" {
					delete(s.game.chat, s.actor)
				} else {
					s.selected.ObjectID = 9
				}
				s.actor = &participant{id: s.selected.ObjectID, name: "Alden", mapBot: true}
				s.actor.here.Store(&presence{})
				s.joinChat()
				q.bot = s.actor
				wantReply = true
			case "other request":
				q.text = "Давай на кач"
			}
			s.bartzReply(q, id, from, private)
			if wantReply {
				expectBartzChat(t, h, 2, "ещё не договаривались")
				return
			}
			if len(h.inbox) != 0 || !s.bartzReplyAfter.IsZero() {
				t.Fatal("unintended reply or cooldown")
			}
		})
	}
}

func testBartzPactStorage(t *testing.T, g *Game) {
	t.Helper()
	pactSettings(t)
	b := openBartzFarmStorage(t, g)
	defer b.leave()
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
	must(h.process(ctx, packet{0x38}.text(b.actor.name+", пати").ints(0)))
	must(b.socialTick())
	if h.actor.invite == nil || h.actor.invite.leader != b.actor || b.actor.pact == nil || b.actor.pact.joined {
		t.Fatal("expected pending invitation")
	}
	must(h.socialTick())
	must(h.process(ctx, packet{0x2a}.ints(1)))
	group := h.actor.roster()
	if group == nil || b.actor.roster() != group || group.members[0] != b.actor {
		t.Fatal("real CT0 admission failed")
	}
	must(h.process(ctx, packet{0x38}.text("Где мы качались?").ints(2).text(b.actor.name)))
	must(b.socialTick())
	for len(h.inbox) > 0 {
		msg := <-h.inbox
		if len(msg) < 9 || msg[0] != 0x4a || le.Uint32(msg[1:]) != uint32(b.actor.id) {
			continue
		}
		name, rest := readText(msg[9:], 32)
		line, tail := readText(rest, 105)
		if le.Uint32(msg[5:]) != 2 || tail == nil || name != b.actor.name || !strings.Contains(line, "в одной пати") ||
			h.actor.roster() != group || b.actor.roster() != group || h.actor.invite != nil {
			t.Fatal("wrong private memory", line)
		}
		t.Log("CT0 party invitation, accepted membership and private recall without another invite")
		return
	}
	t.Fatal("no private memory reply")
}
