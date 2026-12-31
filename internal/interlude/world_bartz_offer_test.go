package interlude

import (
	"testing"
	"time"
)

func offerSettings(t *testing.T) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_OFFER", "1")
	t.Setenv(captainFlag, "1")
	t.Setenv(recruitDeskFlag, "1")
}

func offerFixture(t *testing.T) (*worldTrio, *play, time.Time) {
	t.Helper()
	offerSettings(t)
	w, all, now := deskFixture(t)
	if !w.g.partyRequest(all[0].actor, packet{0x2b}, now) {
		t.Fatal("disband")
	}
	c := all[2]
	c.learned = []skillDefinition{aidRank(1011)}
	c.mp = 50
	meetupExperience(t, w, []*play{c, all[1]}, nil)
	if !w.parties[0].assemble(now) {
		t.Fatal("assemble")
	}
	w.parties[1].members = []*play{c}
	w.recruitDesk.offers.draw = func(int) int { return 0 }
	return w, c, now
}

func TestBartzOfferChoice(t *testing.T) {
	for _, name := range []string{"off", "qa", "world", "missing", "training", "player", "disabled memory", "occupied", "dupe"} {
		t.Run(name, func(t *testing.T) {
			w, c, now := offerFixture(t)
			switch name {
			case "off":
				t.Setenv("L2SOLO_BARTZ_OFFER", "")
			case "qa":
				w.qa = true
			case "world":
				w.g.server.ID = 2
			case "missing":
				w.meetups = nil
			case "training":
				c.learned = nil
			case "player":
				c.worldBot = false
			case "disabled memory":
				t.Setenv("L2SOLO_BARTZ_MEMORY", "")
			case "occupied":
				w.parties[0].trip = &courseTrip{}
			case "dupe":
				c.selected.ClassID = 11
			}
			w.recruitHunters(now, nil)
			if (name == "off") != (c.actor.roster() != nil) || len(w.recruitDesk.offers.pending) != 0 {
				t.Fatal("unexpected offer or instant join")
			}
		})
	}
}

func TestBartzOfferDelayed(t *testing.T) {
	for _, delay := range []int{1, 2, 3} {
		w, c, now := offerFixture(t)
		o := &w.recruitDesk.offers
		o.draw = func(n int) int {
			if n == 3 {
				return delay - 1
			}
			return 0
		}
		p, q := w.parties[0], w.parties[1]
		r := p.members[0].actor.roster()
		for i := range delay {
			w.recruitHunters(now.Add(time.Duration(i)*200*time.Millisecond), nil)
			if !p.formation.offered || !q.formation.offered || !o.busy(&huntingParty{members: []*play{c}}) || len(o.pending) != 1 || o.pending[0].accepted || c.actor.invite != nil || c.actor.roster() != nil {
				t.Fatal("missing reservation or early join", i)
			}
		}
		q.focus = &npc{hp: 20, data: &npcData{Type: "Monster"}}
		w.recruitHunters(now.Add(time.Second), nil)
		if len(o.pending) != 1 || !o.pending[0].accepted || q.offerIdle(now) || c.actor.roster() != nil {
			t.Fatal("combat interrupted")
		}
		q.focus = nil
		c.ready = now.Add(3 * time.Second)
		w.recruitHunters(now.Add(2*time.Second), nil)
		if len(o.pending) != 1 || c.actor.roster() != nil {
			t.Fatal("action interrupted")
		}
		w.recruitHunters(now.Add(3*time.Second), nil)
		w.recruitHunters(now.Add(4*time.Second), nil)
		if len(o.pending) != 0 || len(w.parties) != 1 || len(p.members) != 3 || p.members[2] != c || p.formation.offered || q.formation.offered || c.actor.roster() == nil || c.actor.roster().cursor != r.cursor || c.actor.roster().mode != r.mode {
			t.Fatal("join not committed exactly once")
		}
		for _, s := range []*play{p.members[0], c} {
			count := 0
			for len(s.inbox) > 0 {
				msg := <-s.inbox
				if msg[0] == 0x4a && le.Uint32(msg[5:]) == 2 {
					count++
				}
			}
			if count != 1 {
				t.Fatal("private message count", count)
			}
		}
	}
}

func TestBartzOfferChangedRoster(t *testing.T) {
	w, c, now := offerFixture(t)
	p, q := w.parties[0], w.parties[1]
	w.recruitHunters(now, nil)
	v := w.recruitDesk.offers.pending[0]
	if w.deskInvite(p, q, now, v) {
		t.Fatal("joined before consent")
	}
	v.accepted = true
	if !w.g.partyRequest(p.members[0].actor, packet{0x2b}, now) || !p.assemble(now) {
		t.Fatal("failed to replace roster")
	}
	if w.deskInvite(p, q, now, v) || c.actor.roster() != nil {
		t.Fatal("consent carried over to a different party")
	}
}

func TestBartzOfferRefusal(t *testing.T) {
	for _, delay := range []int{64, 103} {
		w, c, now := offerFixture(t)
		o := &w.recruitDesk.offers
		o.draw = func(n int) int {
			switch n {
			case 100:
				return 97
			case 40:
				return delay - 64
			}
			return 0
		}
		p := w.parties[0]
		w.memory[bartzPair{c.actor.id, p.members[0].actor.id}] = bartzStat{n: 24, avg: 1}
		w.recruitHunters(now, nil)
		if len(o.pending) != 1 || w.offerChance(o.pending[0]) != 97 {
			t.Fatal("ceiling")
		}
		for i := range delay {
			w.recruitHunters(now.Add(time.Duration(i+1)*3*time.Second), nil)
			if len(o.pending) != 0 || c.actor.roster() != nil {
				t.Fatal("premature retry", i)
			}
		}
		w.recruitHunters(now.Add(time.Duration(delay+1)*3*time.Second), nil)
		if len(o.pending) != 1 {
			t.Fatal("no retry")
		}
	}
}

func TestBartzOfferCancel(t *testing.T) {
	for _, name := range []string{"memory", "captain", "other party", "raid", "health", "gone", "clan", "timeout", "role", "off"} {
		t.Run(name, func(t *testing.T) {
			w, c, now := offerFixture(t)
			o := &w.recruitDesk.offers
			p, q := w.parties[0], w.parties[1]
			w.recruitHunters(now, nil)
			if len(o.pending) != 1 {
				t.Fatal("no offer")
			}
			var occupied *huntingParty
			delay := uint64(12)
			switch name {
			case "memory":
				w.memory = nil
			case "captain":
				if !w.g.partyRequest(p.members[0].actor, packet{0xd0}.short(4).text(p.members[1].actor.name), now) {
					t.Fatal("change leader")
				}
			case "other party":
				if !(&huntingParty{members: []*play{w.members[4], c}}).assemble(now) {
					t.Fatal("other duo")
				}
			case "raid":
				q.raid.boss = &npc{}
			case "health":
				p.members[1].health = 0
			case "gone":
				w.parties = w.parties[:1]
			case "clan":
				occupied = p
			case "role":
				c.learned = nil
				delay = 8
			case "off":
				t.Setenv("L2SOLO_BARTZ_OFFER", "")
			case "timeout":
				c.ready = now.Add(time.Minute)
				for range 24 {
					w.recruitHunters(now, nil)
				}
				if len(o.pending) != 1 {
					t.Fatal("early expiry")
				}
			}
			w.recruitHunters(now, occupied)
			if len(o.pending) != 0 || p.formation.offered || q.formation.offered || len(p.members) != 2 || c.actor.invite != nil {
				t.Fatal("stale reservation")
			}
			if name != "off" && o.pause[bartzPair{p.members[0].actor.id, c.actor.id}] != o.tick+delay {
				t.Fatal("wrong pause", o.pause, o.tick)
			}
		})
	}
}

func testBartzOfferStorage(t *testing.T, g *Game) {
	t.Helper()
	offerSettings(t)
	runMeetupDuoStorage(t, g, func(t *testing.T, w *worldTrio) {
		c, known := w.members[1], w.members[3]
		at := position(known.selected)
		p := &huntingParty{origin: at, home: at, members: []*play{known, w.members[2]}}
		q := &huntingParty{origin: at, home: at, members: []*play{c}}
		now := time.Now()
		if !p.assemble(now) {
			t.Fatal("new duo")
		}
		r := known.actor.roster()
		w.parties = []*huntingParty{p, q}
		o := &w.recruitDesk.offers
		o.draw = func(n int) int {
			if n == 3 {
				return 2
			}
			return 0
		}
		for i := range 5 {
			if err := w.partyTick(now.Add(time.Duration(i) * 200 * time.Millisecond)); err != nil {
				t.Fatal(err)
			}
			if i < 3 {
				if len(o.pending) != 1 || c.actor.roster() != nil || c.actor.invite != nil || known.actor.roster() != r || len(w.parties) != 2 {
					t.Fatal("missing offer or early join", i)
				}
			} else if len(o.pending) != 0 || len(w.parties) != 1 || len(p.members) != 3 || p.members[2] != c || c.actor.roster() == nil || c.actor.roster() != known.actor.roster() || c.actor.roster().mode != r.mode || c.actor.roster().cursor != r.cursor {
				t.Fatal("failed delayed CT0 join", i)
			}
		}
	})
}
