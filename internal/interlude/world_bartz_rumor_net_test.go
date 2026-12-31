package interlude

import (
	"testing"
	"time"
)

func netSettings(t *testing.T) {
	t.Helper()
	rumorSettings(t)
	t.Setenv(rumorNetFlag, "1")
	t.Setenv(banterFlag, "1")
	t.Setenv(aidMemoryFlag, "")
}

func netFixture(t *testing.T) (*worldTrio, *play, time.Time) {
	t.Helper()
	netSettings(t)
	w, all := meetupFixture(t)
	w.rumors.net.draw = func(int) int { return 0 }
	w.members = all
	for _, s := range all {
		s.publishPeer()
	}
	h := &participant{id: 101, name: "Guest", owner: "visitor"}
	h.here.Store(&presence{point: position(all[0].selected)})
	guest := &play{game: w.g, life: life{actor: h}}
	guest.joinChat()
	return w, guest, time.Now()
}

func TestBartzRumorNetQuality(t *testing.T) {
	for _, why := range []string{"mutual", "directed", "clan", "near", "duplicate", "same player", "off", "world", "qa", "negative"} {
		t.Run(why, func(t *testing.T) {
			w, h, now := netFixture(t)
			all := w.members
			a, b, c, d := all[0].actor, all[1].actor, all[2].actor, all[3].actor
			for _, s := range all[:2] {
				s.actor.clan = clanRecord{id: a.id, name: "Alpha", leader: s.actor == a}
			}
			meetupExperience(t, w, []*play{all[0], all[2]}, nil)
			meetupExperience(t, w, []*play{all[0], all[3]}, nil)
			meetupExperience(t, w, []*play{all[3], all[0]}, nil)
			recordRumorLocked(h.actor, a, now, false)
			r := h.actor.standing.tales[0]
			want := d
			switch why {
			case "directed":
				delete(w.meetups, bartzPair{d.id, a.id})
				want = c
			case "clan":
				w.meetups = nil
				want = b
			case "near":
				delete(w.meetups, bartzPair{d.id, a.id})
				far := *a.here.Load()
				far.x += 500
				c.here.Store(&far)
			case "duplicate":
				d.owner = a.owner
				want = c
			case "same player":
				d.owner = h.actor.owner
				want = c
			case "off":
				t.Setenv(rumorNetFlag, "")
				want = b
			case "world":
				w.g.server.ID = 2
				want = nil
			case "qa":
				w.qa = true
				want = nil
			case "negative":
				w.memory[bartzPair{a.id, d.id}] = bartzStat{n: 2, avg: -1}
				want = c
			}
			at := now.Add(20 * time.Second)
			w.spreadRumors(at)
			w.spreadRumors(at)
			if want == nil {
				if len(r.ears) != 1 {
					t.Fatal("disabled route")
				}
			} else if len(r.ears) != 2 || r.ears[1].bot.Value() != want {
				t.Fatal("route", r.ears, w.meetups)
			}
		})
	}
}

func TestBartzRumorNetPath(t *testing.T) {
	w, h, now := netFixture(t)
	all := w.members
	a, b, c, d := all[0].actor, all[1].actor, all[2].actor, all[3].actor
	meetupExperience(t, w, all[:2], nil)
	meetupExperience(t, w, []*play{all[2], all[3]}, nil)
	b.clan = clanRecord{id: b.id, name: "Alpha", leader: true}
	c.clan = clanRecord{id: b.id, name: "Alpha"}
	recordRumorLocked(h.actor, a, now, false)
	r := h.actor.standing.tales[0]
	w.spreadRumors(now.Add(20 * time.Second))
	at := now.Add(80 * time.Second)
	w.spreadRumors(at)
	score := func(at time.Time) int { return w.rumorAffinityLocked(h.actor, c, at) }
	if len(r.ears) != 3 || r.ears[2].hops != 2 || score(at) != 144 {
		t.Fatal("two hops", r.ears, score(at))
	}
	for i := range 5 {
		w.spreadRumors(at.Add(time.Duration(i+3) * time.Minute))
	}
	if len(r.ears) != 3 || r.index(d.id) >= 0 || r.ears[0].sent != 1 || r.ears[1].sent != 1 {
		t.Fatal("loop or third hop")
	}
	if score(now.Add(3*rumorDay)) != 0 || score(now.Add(-1)) != 0 {
		t.Fatal("time")
	}
	h.actor.standing.tales = append(h.actor.standing.tales, r)
	if score(at) != 144 {
		t.Fatal("more than one vote")
	}
	c.clan = clanRecord{}
	if score(at) != 0 {
		t.Fatal("broken clan")
	}
	c.clan = clanRecord{id: b.id, name: "Alpha"}
	old := w.g.chat[b]
	delete(w.g.chat, b)
	fresh := &participant{id: b.id, owner: b.owner, mapBot: true, worldHunter: true}
	w.g.chat[fresh] = old
	if score(at) != 0 {
		t.Fatal("relay relog")
	}
	delete(w.g.chat, fresh)
	w.g.chat[b] = old
	delete(w.meetups, bartzPair{a.id, b.id})
	if score(at) != 0 {
		t.Fatal("lost party evidence")
	}
	recordRumorLocked(h.actor, c, at, false)
	if score(at) != rumorDirect {
		t.Fatal("direct testimony")
	}
}

func TestBartzRumorNetWindow(t *testing.T) {
	w, h, now := netFixture(t)
	a, b := w.members[0], w.members[1]
	a.actor.clan = clanRecord{id: a.actor.id, name: "Alpha", leader: true}
	b.actor.clan = clanRecord{id: a.actor.id, name: "Alpha"}
	w.members = append(make([]*play, rumorWindow), b)
	recordRumorLocked(h.actor, a.actor, now, true)
	r := h.actor.standing.tales[0]
	w.spreadRumors(now.Add(20 * time.Second))
	if len(r.ears) != 1 {
		t.Fatal("exceeded window")
	}
	w.spreadRumors(now.Add(200 * time.Second))
	if len(r.ears) != 2 {
		t.Fatal("starved last member")
	}
}

func netResponse(t *testing.T, w *worldTrio, guest *play, at time.Time) {
	t.Helper()
	leader, ordinary, listener := w.members[4], w.members[5], w.members[0]
	p := &huntingParty{members: []*play{leader, ordinary, listener}, home: position(leader.selected), origin: position(leader.selected)}
	if !p.assemble(at) {
		t.Fatal("assemble")
	}
	joinBanterGuest(t, w.g, p, guest, at)
	banterKill(w, p, at, nil)
	if turn := leader.banter.reply; turn == nil || turn.speaker != ordinary.actor.id {
		t.Fatal("baseline", turn)
	}
	w.finishBanter(p, at.Add(3*time.Second))
	ids := banterLines(t, guest)
	if len(ids) != 2 || ids[0] != leader.actor.id || ids[1] != listener.actor.id {
		t.Fatal("no change in speaker", ids)
	}
}

func TestBartzRumorNetReaction(t *testing.T) {
	w, h, now := netFixture(t)
	source, to := w.members[1], w.members[0]
	meetupExperience(t, w, []*play{source, to}, nil)
	recordRumorLocked(h.actor, source.actor, now, false)
	at := now.Add(20 * time.Second)
	w.spreadRumors(at)
	netResponse(t, w, h, at)
}

func testBartzRumorNetStorage(t *testing.T, g *Game) {
	t.Helper()
	netSettings(t)
	runWitnessForStorage(t, g, 1, func(w *worldTrio, h, source *play) {
		w.rumors.net.draw = func(int) int { return 0 }
		middle, to := w.members[3], w.members[0]
		leader, ordinary := w.members[4], w.members[5]
		if rumorCaution(to.actor) >= 2 {
			to, leader = leader, to
			if rumorCaution(to.actor) >= 2 {
				to, ordinary = ordinary, to
			}
		}
		if h.actor.standing == nil || len(h.actor.standing.tales) != 1 || !w.meetupLinked(source.actor, middle.actor) {
			t.Fatal("missing real aid or XP")
		}
		g.nobleSkills = []skillDefinition{{ID: 1323}}
		exec := logisticsSQL(t, w)
		exec("INSERT INTO interlude_clans(leader,name,rank) VALUES($1,'Hunters',1)", middle.actor.id)
		exec("INSERT INTO interlude_members(member,clan) VALUES($1,$1),($2,$1)", middle.actor.id, to.actor.id)
		for _, s := range []*play{middle, to} {
			if err := s.resumeClan(); err != nil {
				t.Fatal(err)
			}
			s.publishPeer()
		}
		r := h.actor.standing.tales[0]
		n := len(h.inbox)
		// The full-HP control cast in the common fixture advances combat by two minutes.
		w.spreadRumors(r.at.Add(200 * time.Second))
		at := r.at.Add(260 * time.Second)
		w.spreadRumors(at)
		if len(r.ears) != 3 || r.ears[2].bot.Value() != to.actor || r.ears[2].route.via.Value() != middle.actor || len(h.inbox) != n {
			t.Fatal("path", r.ears)
		}
		if !g.partyRequest(h.actor, packet{0x2b}, at) {
			t.Fatal("leave")
		}
		home := position(leader.selected)
		p := &huntingParty{members: []*play{leader, ordinary, to}, home: home, origin: home}
		if !p.assemble(at) {
			t.Fatal("regroup")
		}
		joinBanterGuest(t, g, p, h, at)
		prev := g.mobiles[len(g.mobiles)-1]
		mob := &npc{id: prev.id + 1, point: prev.point, hp: prev.maxHP, maxHP: prev.maxHP, respawn: time.Hour, data: prev.data}
		g.mobiles = append(g.mobiles, mob)
		g.npcs[cellID(mob.point)] = []*npc{mob}
		for _, s := range p.members {
			s.visible = nil
		}
		var speakers []int32
		for range 240 {
			at = at.Add(100 * time.Millisecond)
			w.beginHunts()
			if err := w.hunt(p, at); err != nil {
				t.Fatal(err)
			}
			speakers = append(speakers, banterLines(t, h)...)
			if len(speakers) >= 2 {
				break
			}
		}
		if mob.hp != 0 || len(speakers) != 2 || speakers[0] != leader.actor.id || speakers[1] != to.actor.id {
			t.Fatal("second hunt", mob.hp, speakers)
		}
		t.Log("CT0 heal by a player, first hop via real hunting XP, second via SQL clan, same two Banter packets with different responder")
	})
}

func TestBartzRumorNetPulse(t *testing.T) {
	if rumorChance(-5, false) != 1 || rumorChance(0, false) != 6 || rumorChance(7, false) != 30 || rumorChance(2, true) != 35 {
		t.Fatal("chance")
	}
	w, h, now := netFixture(t)
	a, b := w.members[0], w.members[1]
	if rumorLead(a, 8) != 108 || rumorLead(b, 3) != 3 {
		t.Fatal("lead")
	}
	meetupExperience(t, w, w.members[:2], nil)
	recordRumorLocked(h.actor, a.actor, now, false)
	r := h.actor.standing.tales[0]
	w.rumors.net.draw = func(limit int) int { return limit - 1 }
	at := now.Add(20 * time.Second)
	w.spreadRumors(at)
	if len(r.ears) != 1 || r.ears[0].next.Sub(at) != 64999*time.Millisecond {
		t.Fatal("retry")
	}
	w.rumors.net.draw = func(int) int { return 0 }
	at = at.Add(65 * time.Second)
	w.spreadRumors(at)
	if len(r.ears) != 2 || w.rumorEligible(a.actor, at.Add(59*time.Second)) || w.rumorEligible(b.actor, at.Add(29*time.Second)) || !w.rumorEligible(b.actor, at.Add(30*time.Second)) {
		t.Fatal("quiet")
	}
	w.spreadRumors(at.Add(time.Minute))
	if len(w.rumors.net.quiet) != 0 {
		t.Fatal("stale")
	}
}

func TestBartzRumorNetBounds(t *testing.T) {
	w, h, now := netFixture(t)
	a, b := w.members[0].actor, w.members[1].actor
	for i := range 7 {
		recordRumorLocked(h.actor, a, now.Add(-time.Duration(i+1)*3*time.Minute), false)
	}
	w.rumors.net.draw = func(limit int) int { return limit - 1 }
	w.spreadRumors(now)
	delayed := 0
	for _, r := range h.actor.standing.tales {
		if r.ears[0].next.After(now) {
			delayed++
		}
	}
	if delayed != 6 {
		t.Fatal("sender budget", delayed)
	}
	h.actor.standing.saved = &aidSnapshot{actor: h.actor, links: map[int32]officerLink{b.id: {trust: 8, aids: 2, last: now, help: now}}}
	if rumorOrder(h.actor, b, 0, now) != 9 {
		t.Fatal("order")
	}
	w.memory[bartzPair{b.id, a.id}] = bartzStat{n: 2, avg: -1}
	if w.rumorAllowed(h.actor, a, b) {
		t.Fatal("avoidance")
	}
}

func TestBartzRumorNetVisibility(t *testing.T) {
	netSettings(t)
	a, b := witnessPair(t, aidRank(1011))
	if !b.rumorWitnessVisible(a.actor) {
		t.Fatal("missing visible player")
	}
	v := *a.actor.view.Load()
	v.generation++
	a.actor.publishView(&v)
	if b.rumorWitnessVisible(a.actor) {
		t.Fatal("replacement session")
	}
}
