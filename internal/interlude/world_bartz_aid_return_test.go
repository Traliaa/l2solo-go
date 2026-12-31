package interlude

import (
	"testing"
	"time"

	"l2solo/internal/storage"
)

func returnSettings(t *testing.T) {
	t.Helper()
	for _, key := range []string{witnessFlag, aidMemoryFlag, "L2SOLO_BARTZ_AID", aidReturnFlag} {
		t.Setenv(key, "1")
	}
}

func returnPair(t *testing.T) (*huntingParty, *play, *play, time.Time) {
	t.Helper()
	returnSettings(t)
	p, b, h := aidPair(t)
	b.game.server.ID = 1
	b.actor.worldHunter = true
	for _, s := range []*play{b, h} {
		s.user = s.actor.name
		s.actor.owner = s.user
		s.selected.OwnerName = s.user
		s.health = 60
		s.regen = time.Now().Add(time.Minute)
		s.publishPeer()
	}
	now := time.Now()
	at := now.Add(-time.Hour)
	h.actor.standing = &bartzStanding{saved: &aidSnapshot{actor: h.actor, asOf: now, links: map[int32]officerLink{b.actor.id: {aids: 1, trust: 5, last: at, help: at}}}}
	return p, b, h, now
}

func TestBartzReturnOrder(t *testing.T) {
	for _, why := range []string{"tie", "disabled", "world", "other", "stale", "future", "faded", "rumors", "slot", "channel", "qa", "left", "unknown", "range", "full", "pending", "critical", "threat"} {
		t.Run(why, func(t *testing.T) {
			p, b, h, now := returnPair(t)
			m := h.actor.standing.saved
			want := b.actor
			switch why {
			case "tie":
				want = h.actor
			case "disabled":
				t.Setenv(aidReturnFlag, "")
			case "world":
				b.game.server.ID = 2
			case "other":
				m.links[777] = m.links[b.actor.id]
				delete(m.links, b.actor.id)
			case "stale", "future", "faded":
				at := now.Add(-aidMemoryTTL)
				if why == "future" {
					at = now.Add(time.Hour)
				}
				if why == "faded" {
					at = now.Add(-20 * 24 * time.Hour)
				}
				m.links[b.actor.id] = officerLink{aids: 1, trust: 5, last: at, help: at}
			case "rumors":
				h.actor.standing.saved = nil
				recordRumorLocked(h.actor, b.actor, now, false)
			case "slot":
				m.actor = &participant{id: h.actor.id + 1, owner: h.user}
			case "channel":
				b.actor.roster().channelPool = true
			case "qa":
				b.qaPilot = true
			case "left":
				h.actor.party.Store(nil)
			case "unknown":
				b.learned = nil
				want = nil
			case "range":
				h.selected.PosX += 650
			case "full":
				h.health = 100
				b.health = 100
				want = nil
			case "pending":
				h.actor.shields.healing = 10
			case "critical":
				b.health = 33
			case "threat":
				b.health, h.health = 45, 45
				n := &npc{id: 29, hp: 100, data: &npcData{Type: "Monster"}}
				n.provoke(b.actor)
				b.visible = map[int32]*npc{n.id: n}
			}
			h.publishPeer()
			b.publishPeer()
			if got := p.bartzPatient(now); got.patient != want {
				t.Fatal("patient", got.patient == h.actor, got.returnHelp.rank)
			}
			if why == "full" {
				before := b.mp
				if err := p.aid(now); err != nil || b.mp != before || len(b.pending) != 0 {
					t.Fatal("unnecessary heal", err)
				}
			}
		})
	}
}

func TestBartzReturnRequest(t *testing.T) {
	p, b, h, _ := returnPair(t)
	ask := func(text string) {
		t.Helper()
		if err := h.say(packet{}.text(text).ints(3)); err != nil {
			t.Fatal(err)
		}
	}
	ask("хил другого")
	if got := p.bartzPatient(time.Now()); got.returnHelp.rank != 1 {
		t.Fatal("ambiguous request", got)
	}
	ask("Хил меня!")
	now := time.Now()
	best := p.bartzPatient(now)
	if best.returnHelp.rank != 2 || best.patient != h.actor {
		t.Fatal("missing request")
	}
	if got := p.bartzPatient(best.returnHelp.request.Add(8 * time.Second)); got.returnHelp.rank != 1 {
		t.Fatal("expired request")
	}
	r := &partyRoster{members: []*participant{b.actor, h.actor}}
	b.actor.party.Store(r)
	h.actor.party.Store(r)
	if best.returnHelp.valid(b, h.actor, now) || p.bartzPatient(now).returnHelp.rank != 1 {
		t.Fatal("roster change")
	}
	ask("полечи меня")
	now = time.Now()
	if err := p.aid(now); err != nil || len(b.pending) != 1 || b.pending[0].recipient.actor != h.actor || b.pending[0].witness != nil || !h.actor.standing.aidRequest.at.IsZero() {
		t.Fatal("heal or request consumption", err)
	}
	if err := p.aid(now); err != nil || len(b.pending) != 1 || b.mp != 78 {
		t.Fatal("in-flight duplicate", err)
	}
	tickShield(t, b, b.ready)
	if !h.actor.awaitingHeal() || b.mp != 70 || h.health != 60 {
		t.Fatal("delivery or cost")
	}
	tickShield(t, h, b.ready)
	if h.health <= 60 || h.actor.standing.saved.links[b.actor.id].aids != 1 {
		t.Fatal("receipt")
	}
}

func testBartzReturnStorage(t *testing.T, g *Game) {
	t.Helper()
	returnSettings(t)
	runWitnessForStorage(t, g, 2, func(_ *worldTrio, player, hunter *play) {
		ctx := t.Context()
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		human, bot := player.actor, hunter.actor
		player.leave()
		hunter.leave()
		_, err := g.db.ExecContext(ctx, "INSERT INTO interlude_training(character_id,skill_id,skill_level) VALUES ($1,1011,1) ON CONFLICT DO NOTHING", bot.id)
		must(err)
		next := &Game{gamePack: g.gamePack, server: g.server, db: g.db, q: storage.New(g.db), active: map[string]bool{}, pending: map[string]pass{}, reference: g.reference}
		login := func(owner string, worldBot bool) *play {
			t.Helper()
			s := &play{ctx: ctx, game: next, user: owner, worldBot: worldBot, stream: &stream{Conn: &packetSink{}}}
			must(s.list(ctx))
			must(s.process(ctx, packet{13}.ints(0)))
			must(s.process(ctx, packet{3}))
			s.publishPeer()
			return s
		}
		h := login(human.owner, false)
		defer h.leave()
		b := login(bot.owner, true)
		defer b.leave()
		if b.actor == bot || h.actor == human || b.actor.id != bot.id || h.actor.id != human.id {
			t.Fatal("identity")
		}
		now := time.Now()
		if !next.partyRequest(b.actor, packet{0x29}.text(h.actor.name).ints(3), now) || !next.partyRequest(h.actor, packet{0x2a}.ints(1), now) {
			t.Fatal("party")
		}
		for _, s := range []*play{b, h} {
			s.health = s.base().hp * .6
			s.regen = now.Add(time.Minute)
			s.publishPeer()
		}
		must(b.syncPeers())
		must(h.syncPeers())
		p := &huntingParty{members: []*play{b}}
		t.Setenv(aidReturnFlag, "")
		if p.bartzPatient(now).patient != b.actor {
			t.Fatal("original order")
		}
		t.Setenv(aidReturnFlag, "1")
		if choice := p.bartzPatient(now); choice.patient != h.actor || choice.returnHelp.rank != 1 {
			t.Fatal("memory not restored", choice.returnHelp.rank)
		}
		must(h.process(ctx, packet{0x38}.text("Хил меня").ints(3)))
		now = time.Now()
		if p.bartzPatient(now).returnHelp.rank != 2 {
			t.Fatal("request")
		}
		mp, hp := b.mp, h.health
		must(p.aid(now))
		if len(b.pending) != 1 || b.pending[0].recipient.actor != h.actor || b.pending[0].spell.id != 1011 || b.pending[0].witness != nil {
			t.Fatal("cast")
		}
		tickShield(t, b, b.ready)
		tickShield(t, h, b.ready)
		if h.health <= hp || b.mp != mp-10 {
			t.Fatal("healing or MP", h.health, hp, b.mp, mp)
		}
		var count, total int
		must(g.db.QueryRowContext(ctx, "SELECT count(*),coalesce(sum(aids),0) FROM public.bot_aid_memory WHERE helper IN ($1,$2)", human.id, bot.id).Scan(&count, &total))
		if count != 1 || total != 1 {
			t.Fatal("recursive credit")
		}
		standingPacket(t, h, b, "")
		t.Log("new Game, same CT0 characters, tied triage and one real targeted return heal, no second aid receipt")
	})
}

func TestBartzReturnRequestInstant(t *testing.T) {
	_, b, h, now := returnPair(t)
	r := h.actor.roster()
	if r == nil {
		t.Fatal("missing party")
	}
	h.noteAidReturnLocked(r, "хил меня", now)
	choice := b.aidReturnChoice(r, h.actor, now)
	if choice.rank != 2 {
		t.Fatal("request not registered")
	}
	copy := choice
	copy.request = now.In(time.FixedZone("test", 3*60*60))
	if !choice.matches(copy) {
		t.Fatal("same instant in another zone")
	}
	copy.consume(b.game, h.actor)
	if !h.actor.standing.aidRequest.at.IsZero() {
		t.Fatal("request still pending")
	}
	next := now.Add(time.Second)
	h.noteAidReturnLocked(r, "хил меня", next)
	copy.consume(b.game, h.actor)
	if !h.actor.standing.aidRequest.at.Equal(next) {
		t.Fatal("newer request consumed")
	}
}
