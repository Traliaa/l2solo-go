package interlude

import (
	"testing"
	"time"
)

func clanReviewSettings(t *testing.T, w *worldTrio) {
	t.Helper()
	for _, flag := range []string{clanReviewFlag, clanExpeditionFlag, "L2SOLO_BARTZ_MEMORY"} {
		t.Setenv(flag, "1")
	}
	w.initNotebook()
}

func clanReviewPull(w *worldTrio, p *huntingParty, now time.Time, success bool) time.Time {
	n := &npc{data: &npcData{Type: "Monster"}, hp: 100}
	n.data.Reward.XP = 10
	p.focus = n
	w.observeBartzPull(p, now)
	if success {
		n.hp = 0
		for _, s := range p.members {
			s.selected.Xp++
		}
		now = now.Add(time.Second)
	} else {
		now = now.Add(91 * time.Second)
	}
	w.observeBartzPull(p, now)
	w.observeBartzPull(p, now.Add(time.Millisecond))
	p.focus = nil
	w.observeBartzPull(p, now.Add(2*time.Millisecond))
	return now.Add(time.Second)
}

func TestBartzClanReview(t *testing.T) {
	for _, why := range []string{"repeat", "off", "memory", "expedition", "world", "qa", "local", "guest", "channel", "mixed", "new roster", "lead", "new clan", "expired", "success", "positive memory", "death", "change during pull", "change target"} {
		t.Run(why, func(t *testing.T) {
			w, p, l := clanPlanFixture(t)
			clanReviewSettings(t, w)
			now := clanReviewPull(w, p, time.Now(), false)
			first := w.clanPlans.reviews[l.actor.id]
			if first.paused || first.until.IsZero() {
				t.Fatal("missing or duplicate first timeout")
			}
			m := p.members[1]
			roster := l.actor.roster()
			replace := func() {
				other := &partyRoster{members: roster.members}
				for _, s := range p.members {
					s.actor.party.Store(other)
				}
			}
			want := false
			switch why {
			case "repeat":
				want = true
			case "off":
				t.Setenv(clanReviewFlag, "")
			case "memory":
				t.Setenv("L2SOLO_BARTZ_MEMORY", "")
			case "expedition":
				t.Setenv(clanExpeditionFlag, "")
			case "world":
				w.g.server.ID = 2
			case "qa":
				w.qa = true
			case "local":
				m.localMapBot = true
			case "guest":
				m.worldBot = false
			case "channel":
				m.actor.looters.Store(&channelView{})
			case "mixed":
				m.actor.clan = clanRecord{}
			case "new roster":
				replace()
			case "lead":
				roster.members[0], roster.members[1] = roster.members[1], roster.members[0]
			case "new clan":
				for _, s := range p.members {
					s.actor.clan.name = "Other"
				}
			case "expired":
				now = first.until
			case "success":
				now = clanReviewPull(w, p, now, true)
				if len(w.clanPlans.reviews) != 0 {
					t.Fatal("success did not reset streak")
				}
			case "positive memory":
				w.memory[bartzPair{l.actor.id, m.actor.id}] = bartzStat{n: 20, avg: .8}
			case "death", "change during pull", "change target":
				n := &npc{data: &npcData{Type: "Monster"}, hp: 100}
				n.data.Reward.XP = 10
				p.focus = n
				w.observeBartzPull(p, now)
				switch why {
				case "death":
					m.health = 0
					want = true
				case "change during pull":
					replace()
				case "change target":
					m.health *= .7
					p.focus = nil
				}
				now = now.Add(91 * time.Second)
				w.observeBartzPull(p, now)
				if !want && w.clanPlans.reviews[l.actor.id] != first {
					t.Fatal("invalid episode recorded")
				}
			}
			if why != "death" && why != "change during pull" && why != "change target" {
				now = clanReviewPull(w, p, now, false)
			}
			if got := w.clanReviewPaused(p, now); got != want {
				t.Fatalf("pause=%v, want %v", got, want)
			}
			if why == "repeat" {
				until := w.clanPlans.reviews[l.actor.id].until
				later := clanReviewPull(w, p, now, false)
				if !w.clanReviewPaused(p, later) || w.clanPlans.reviews[l.actor.id].until != until || w.clanReviewPaused(p, until) || len(w.clanPlans.reviews) != 0 {
					t.Fatal("deadline or cleanup")
				}
			}
		})
	}
}

// testClanPlansStorage verifies normal launch, DB checks and release on
// the same monster once this cooldown has elapsed.
func testClanReviewStorage(t *testing.T, w *worldTrio, mob *npc, now time.Time) time.Time {
	t.Helper()
	clanReviewSettings(t, w)
	p := w.parties[0]
	now = clanReviewPull(w, p, now, false)
	if w.clanReviewPaused(p, now) {
		t.Fatal("one pull caused a pause")
	}
	now = clanReviewPull(w, p, now, false)
	if !w.clanReviewPaused(p, now) || !w.clanObjective(p, mob, now) {
		t.Fatal("expected paused team with eligible objective")
	}
	if got, err := w.tryBartzClanExpedition(now); err != nil || got != nil || w.clanPlans.run != nil || p.focus != nil || w.claims[mob] != nil || !w.clanPlans.expedition.next.Equal(now.Add(5*time.Second)) {
		t.Fatal("paused clan took an objective", err)
	}
	t.Log("two observed timeouts, no claim during clan review")
	return now.Add(2 * time.Minute)
}
