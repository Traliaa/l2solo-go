package interlude

import (
	"testing"
	"time"
)

func TestBartzGiranSurveySample(t *testing.T) {
	g := &Game{chat: map[*participant]chan packet{}}
	add := func(level int32) *participant {
		a := &participant{}
		a.here.Store(&presence{level: level})
		a.view.Store(&peerView{level: level})
		g.chat[a] = make(chan packet, 1)
		return a
	}
	now := time.Now()
	var survey giranSurvey
	survey.sample(g, now)
	if survey.average != 0 || survey.next != now.Add(time.Minute) {
		t.Fatal("empty", survey)
	}
	add(10)
	b := add(11)
	b.mapBot, b.worldHunter = true, true
	add(70).here.Store(nil)
	add(70).view.Store(nil)
	add(70).view.Store(&peerView{level: 70, dead: true})
	add(70).mapBot = true
	add(70).view.Store(&peerView{level: 70, peerLook: peerLook{originalClass: 88}})
	survey.sample(g, now.Add(time.Minute-time.Nanosecond))
	if survey.average != 0 {
		t.Fatal("early refresh")
	}
	survey.sample(g, now.Add(time.Minute))
	if survey.average != 11 {
		t.Fatal("rounding or excluded actor", survey)
	}
	clear(g.chat)
	add(99)
	survey.sample(g, now.Add(119*time.Second))
	if survey.average != 11 {
		t.Fatal("did not preserve snapshot")
	}
	survey.sample(g, now.Add(2*time.Minute))
	if survey.average != 80 {
		t.Fatal("CT0 cap", survey)
	}
	clear(g.chat)
	survey.sample(g, now.Add(3*time.Minute))
	if survey.average != 0 {
		t.Fatal("stale empty world", survey)
	}
}

func TestBartzGiranSurveyRate(t *testing.T) {
	for level, want := range map[int32]string{1: "NG", 19: "NG", 20: "D", 39: "D", 40: "C", 51: "C", 52: "B", 60: "B", 61: "A", 75: "A", 76: "S", 80: "S"} {
		if got := giranExpertise(level); got != want {
			t.Fatal(level, got)
		}
	}
	s := giranSurvey{average: 40}
	if s.rate(39) != 40 || s.rate(41) != 4 || s.rate(40) != 0 || s.rate(38) != 44 {
		t.Fatal("grade penalty")
	}
	s.average = 1
	if s.rate(80) != 276 {
		t.Fatal("distance cap")
	}
}

func surveyWorld(t *testing.T) (*worldTrio, *play, *play) {
	t.Helper()
	w, a, b := competitionWorld(t, 80)
	t.Setenv("L2SOLO_BARTZ_COMPETITION", "")
	t.Setenv("L2SOLO_BARTZ_GIRAN_SURVEY", "1")
	c := w.g.classes[0]
	levels := bartzPartyWorld().g.classes[4]
	c.curve, c.gains = levels.curve, levels.gains
	w.g.classes[0] = c
	for _, s := range w.members {
		s.joinChat()
		s.selected.Xp = 100
		if s == b {
			s.selected.Xp = 1000
		}
		s.health = s.base().hp
		s.publishPeer()
	}
	return w, a, b
}

func TestBartzGiranSurveyQueue(t *testing.T) {
	now := time.Now()
	w, a, b := surveyWorld(t)
	first, second := w.parties[0], w.parties[1]
	if err := w.market(now); err != nil || b.store == nil || a.store != nil || w.giranStalls.survey.average != 6 || w.parties[0] != first || w.parties[1] != second {
		t.Fatal("ranked opening", err, w.giranStalls.survey, a.base().level, b.base().level)
	}
	quote, deadline := b.store, w.giranStalls.active[b]
	if err := w.market(now.Add(3 * time.Second)); err != nil || a.store == nil || w.giranStalls.survey.fair {
		t.Fatal("FIFO pass", err)
	}
	if err := w.market(now.Add(time.Minute)); err != nil || b.store != quote || w.giranStalls.active[b] != deadline || b.count(1060) != 80 || b.count(57) != 50000 {
		t.Fatal("changed active stall", err)
	}
}

func TestBartzGiranSurveyWindow(t *testing.T) {
	now := time.Now()
	w, a, b := surveyWorld(t)
	w.parties = append(w.parties[:1], make([]*huntingParty, 79)...)
	for i := 1; i < 80; i++ {
		w.parties[i] = &huntingParty{}
	}
	w.parties = append(w.parties, &huntingParty{members: []*play{b}})
	if err := w.market(now); err != nil || a.store == nil || b.store != nil {
		t.Fatal("looked beyond 80 parties", err)
	}
	w, a, b = surveyWorld(t)
	w.giranStalls.survey.average = 5
	b.selected.Xp = a.selected.Xp
	w.giranStalls.turn = 1
	pool := w.rankedStalls(now, 2)
	if len(pool) != 2 || pool[0].s != b || pool[1].s != a {
		t.Fatal("unstable tie", pool)
	}
	b.activeSlot = 1
	a.actor.pendingInvite.Store(true)
	if len(w.rankedStalls(now, 2)) != 0 {
		t.Fatal("subclass or invited owner")
	}
}

func TestBartzGiranSurveyDisabled(t *testing.T) {
	for i := range 4 {
		w, a, b := surveyWorld(t)
		switch i {
		case 0:
			t.Setenv("L2SOLO_BARTZ_GIRAN_SURVEY", "")
		case 1:
			w.qa = true
		case 2:
			w.g.server.ID = 2
		case 3:
			t.Setenv("L2SOLO_BARTZ_STALLS", "")
		}
		if err := w.bartzStalls(time.Now()); err != nil || !w.giranStalls.survey.next.IsZero() || b.store != nil || (i == 0) != (a.store != nil) {
			t.Fatal("disabled", i, err)
		}
	}
}
