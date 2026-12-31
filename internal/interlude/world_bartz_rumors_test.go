package interlude

import (
	"testing"
	"time"
	"weak"
)

func rumorSettings(t *testing.T) {
	t.Helper()
	t.Setenv(rumorsFlag, "1")
	t.Setenv(witnessFlag, "1")
}

func TestBartzRumorsWitness(t *testing.T) {
	for _, why := range []string{"heal", "mana", "world", "off", "failed"} {
		t.Run(why, func(t *testing.T) {
			rumorSettings(t)
			d := aidRank(1011)
			if why == "mana" {
				d = aidRank(1013)
				d.Attack.magicLevel = 28
			}
			a, b := witnessPair(t, d)
			a.user, a.actor.owner, a.selected.OwnerName = "guest", "guest", "guest"
			if why == "off" {
				t.Setenv(rumorsFlag, "")
			}
			if why == "world" {
				a.game.server.ID = 2
			}
			now := time.Now()
			b.actor.markOffense(now)
			castShield(t, a, now)
			tickShield(t, a, a.ready)
			if why == "failed" {
				b.health = 100
			}
			if a.actor.standing != nil {
				t.Fatal("premature")
			}
			tickShield(t, b, a.ready)
			book := a.actor.standing
			if why == "heal" || why == "mana" {
				if book == nil || len(book.tales) != 1 || book.tales[0].mana != (why == "mana") || book.tales[0].ears[0].bot.Value() != b.actor {
					t.Fatal(book)
				}
			} else if book != nil {
				t.Fatal("unexpected record")
			}
		})
	}
}

func TestBartzRumorsTree(t *testing.T) {
	now := time.Now()
	h := &participant{id: 100, owner: "guest"}
	bots := make([]*participant, 34)
	for i := range bots {
		bots[i] = &participant{id: int32(i + 1), mapBot: true, worldHunter: true}
	}
	a, b, c, d, e := bots[0], bots[1], bots[2], bots[3], bots[4]
	recordRumorLocked(h, a, now, true)
	recordRumorLocked(h, b, now, true)
	recordRumorLocked(h, b, now, true)
	r := h.standing.tales[0]
	if len(r.ears) != 2 {
		t.Fatal("duplicate vote")
	}
	recordRumorLocked(h, c, now, false)
	if len(r.ears) != 1 || r.mana || r.ears[0].id != c.id {
		t.Fatal("upgrade")
	}
	at := now.Add(20 * time.Second)
	if r.tell(c, a, true, false, at.Add(-1)) || r.tell(c, a, false, false, at) || r.tell(c, c, true, true, at) || !r.tell(c, a, true, true, at) || r.ears[1].quality != 78 {
		t.Fatal("first relay")
	}
	if r.tell(c, b, true, false, at) || r.tell(a, b, true, false, at.Add(time.Minute-1)) || !r.tell(a, b, false, true, at.Add(time.Minute)) || r.ears[2].quality != 48 {
		t.Fatal("second relay")
	}
	if r.tell(c, b, true, true, at.Add(2*time.Minute)) || !r.tell(c, d, true, false, at.Add(2*time.Minute)) || r.tell(c, e, true, false, at.Add(4*time.Minute)) {
		t.Fatal("duplicate or third send")
	}
	if !r.tell(b, e, true, false, at.Add(3*time.Minute)) || r.ears[4].quality != 37 || r.tell(e, bots[5], true, true, at.Add(7*time.Minute)) {
		t.Fatal("depth")
	}
	if (rumorEar{quality: 33}).ready(now) || !(rumorEar{quality: 34}).ready(now) {
		t.Fatal("threshold")
	}
	for _, p := range bots {
		r.witness(p, at)
	}
	if len(r.ears) != 32 || r.ears[1].hops != 0 || r.ears[1].sent != 1 {
		t.Fatal("audience or promotion")
	}
	for i := 1; i <= 24; i++ {
		recordRumorLocked(h, a, now.Add(time.Duration(i)*2*time.Minute), true)
	}
	if len(h.standing.tales) != 24 || h.standing.tales[23] == r {
		t.Fatal("history")
	}
}

func TestBartzRumorsReaction(t *testing.T) {
	rumorSettings(t)
	w, p, h, now := banterFixture(t)
	h.actor.owner = "guest"
	a, b := p.members[0].actor, p.members[1].actor
	w.members = p.members
	recordRumorLocked(h.actor, b, now, false)
	w.spreadRumors(now.Add(20 * time.Second))
	if len(h.actor.standing.tales[0].ears) != 1 {
		t.Fatal("no friendship")
	}
	b.clan = clanRecord{id: b.id, name: "Alpha", leader: true}
	a.clan = clanRecord{id: b.id, name: "Alpha"}
	at := now.Add(40 * time.Second)
	w.spreadRumors(at)
	if got := w.g.rumorBiasLocked(h.actor, a, at, false); got != 2 {
		t.Fatal(got)
	}
	if !w.rumorTeam(a.roster(), a, at) {
		t.Fatal("positive impression")
	}
	banterKill(w, p, at, nil)
	if turn := p.members[0].banter.reply; turn == nil || turn.topic != "team" {
		t.Fatal("reaction", turn)
	}
	if ids := banterLines(t, h); len(ids) != 1 || ids[0] != a.id {
		t.Fatal(ids)
	}
	if w.g.rumorBiasLocked(h.actor, a, now.Add(-1), false) != 0 || w.g.rumorBiasLocked(h.actor, a, now.Add(3*rumorDay), false) != 0 || w.g.rumorBiasLocked(h.actor, a, now.Add(2*rumorDay), true) != 0 {
		t.Fatal("age")
	}
	old := w.g.chat[b]
	delete(w.g.chat, b)
	if w.g.rumorBiasLocked(h.actor, a, at, false) != 0 {
		t.Fatal("source left")
	}
	w.g.chat[b] = old
	recordRumorLocked(h.actor, a, at, false)
	if w.g.rumorBiasLocked(h.actor, a, at, false) != 0 {
		t.Fatal("direct testimony")
	}
}

func TestBartzRumorsSessions(t *testing.T) {
	rumorSettings(t)
	w, all := meetupFixture(t)
	w.members = all
	a, b := all[0].actor, all[1].actor
	meetupExperience(t, w, all[:2], nil)
	h := &participant{id: 100, owner: "guest"}
	h.here.Store(&presence{})
	w.g.chat[h] = make(chan packet, 1)
	now := time.Now()
	recordRumorLocked(h, a, now, true)
	at := now.Add(20 * time.Second)
	w.spreadRumors(at)
	recordRumorLocked(h, b, at, false)
	r := h.standing.tales[0]
	if !r.mana || len(r.ears) != 2 || w.g.rumorBiasLocked(h, b, at, false) != 1 {
		t.Fatal("post relay change", r)
	}
	for _, old := range []*participant{h, b} {
		fresh := &participant{id: old.id, owner: old.owner, worldHunter: old.worldHunter, mapBot: old.mapBot}
		fresh.here.Store(&presence{})
		w.g.chat[fresh] = make(chan packet, 1)
		if w.g.rumorBiasLocked(fresh, b, at, false) != 0 || w.g.rumorBiasLocked(h, fresh, at, false) != 0 {
			t.Fatal("session reuse")
		}
		delete(w.g.chat, fresh)
	}
	b.standing = &bartzStanding{links: map[weak.Pointer[participant]]officerLink{weak.Make(h): {trust: 3, aids: 1, last: now, help: now}}}
	if w.g.rumorBiasLocked(h, b, at, false) != 0 {
		t.Fatal("Standing priority")
	}
}

func testBartzRumorsStorage(t *testing.T, g *Game) {
	t.Helper()
	rumorSettings(t)
	runWitnessForStorage(t, g, 1, func(w *worldTrio, h, b *play) {
		if h.actor.standing == nil || len(h.actor.standing.tales) != 1 {
			t.Fatal("real healing not recorded")
		}
		r := h.actor.standing.tales[0]
		to := w.members[3].actor
		if !w.meetupLinked(b.actor, to) || r.mana || len(r.ears) != 1 {
			t.Fatal("missing first-hand evidence")
		}
		pending := len(h.inbox)
		w.spreadRumors(r.at.Add(17 * time.Second))
		if len(r.ears) != 1 {
			t.Fatal("early")
		}
		now := r.at.Add(20 * time.Second)
		w.spreadRumors(now)
		if len(r.ears) != 2 || r.ears[1].bot.Value() != to || g.rumorBiasLocked(h.actor, to, now, false) != 2 || g.rumorBiasLocked(h.actor, b.actor, now, false) != 0 {
			t.Fatal("missing relay", r)
		}
		if len(h.inbox) != pending {
			t.Fatal("rumors generated a player packet")
		}
		h.leave()
		w.spreadRumors(now.Add(2 * time.Minute))
		if len(r.ears) != 2 {
			t.Fatal("continued after logout")
		}
		t.Log("real CT0 healing, delayed internal impression through a shared XP session, no extra chat")
	})
}
