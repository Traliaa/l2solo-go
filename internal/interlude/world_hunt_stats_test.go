package interlude

import (
	"testing"
	"time"
)

func TestHuntWindow(t *testing.T) {
	r, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	s, n := responseFighter(t, r, point{spawnX, spawnY, spawnZ})
	p := huntingParty{members: []*play{s}, home: n.point}
	var h huntWindow
	now := time.Now()
	if err = p.pulse(now); err != nil {
		t.Fatal(err)
	}
	h.observe(&p, now)
	h.observe(&p, now.Add(200*time.Millisecond))
	if h.assigned != 1 || h.started != 1 || h.immediate != 1 || h.casting != 2 || h.waiting != 0 {
		t.Fatal(h)
	}
	s.auto = nil
	s.pending = nil
	s.ready = time.Time{}
	p.focus = nil
	h.observe(&p, now.Add(time.Second))
	p.focus = n
	s.move.path = []point{n.point}
	h.observe(&p, now.Add(2*time.Second))
	s.move.path = nil
	s.ready = now.Add(4 * time.Second)
	h.observe(&p, now.Add(3*time.Second))
	s.pending = []impact{{heal: &skillDefinition{ID: 1011}}}
	h.observe(&p, now.Add(4*time.Second))
	s.pending = nil
	h.observe(&p, now.Add(5*time.Second))
	h.observe(&p, now.Add(6*time.Second))
	if h.moving != 1 || h.cooldown != 1 || h.support != 1 || h.waiting != 2 || h.longest != time.Second || h.actor != s.actor.id || h.mob != n.data.ID {
		t.Fatal(h)
	}
	s.pending = []impact{{target: n}}
	h.observe(&p, now.Add(7*time.Second))
	if h.started != 2 || h.immediate != 1 || h.late != 1 || h.slowest != 5*time.Second {
		t.Fatal(h)
	}
	h.report(1, now.Add(59*time.Second))
	if h.ticks != 9 {
		t.Fatal(h)
	}
	h.report(1, now.Add(time.Minute))
	h.observe(&p, now.Add(61*time.Second))
	if h.ticks != 1 || h.started != 0 || h.assigned != 0 {
		t.Fatal("duplicate across windows", h)
	}
}

func TestHuntWindowArrival(t *testing.T) {
	r, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	s, n := responseFighter(t, r, point{spawnX, spawnY, spawnZ})
	p := huntingParty{members: []*play{s}, home: n.point, focus: n}
	now := time.Now()
	s.move.path = []point{n.point}
	p.response.begin(n, p.members, now)
	var h huntWindow
	h.observe(&p, now)
	s.move.path = nil
	if err = p.pulse(now.Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	h.observe(&p, now.Add(2*time.Second))
	if h.lost != 0 || h.started != 1 || h.moving != 1 || h.late != 1 || p.response.cursor != 0 || s.auto != n {
		t.Fatal("lost on arrival", h)
	}
}

func TestHuntWindowLost(t *testing.T) {
	r, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	s, n := responseFighter(t, r, point{spawnX, spawnY, spawnZ})
	now := time.Now()
	p := huntingParty{members: []*play{s}, trip: &courseTrip{actor: s, target: n}}
	var h huntWindow
	h.observe(&p, now)
	p.trip.back = true
	h.observe(&p, now.Add(time.Second))
	h.observe(&p, now.Add(2*time.Second))
	p.waitingParty = true
	h.observe(&p, now.Add(3*time.Second))
	p.waitingParty = false
	p.resting = true
	h.observe(&p, now.Add(4*time.Second))
	if h.assembly != 1 || h.resting != 1 || h.assigned != 1 || h.started != 0 || h.lost != 1 || h.lostLive != 1 || h.lostDead != 0 || h.none != 2 {
		t.Fatal(h)
	}
}

func BenchmarkHuntObservation(b *testing.B) {
	a := &participant{id: 1}
	n := &npc{id: 71, data: &npcData{Type: "Monster", ID: 20001}}
	s := &play{inside: true, visible: map[int32]*npc{71: n}}
	s.actor = a
	s.health = 100
	s.auto = n
	p := huntingParty{members: []*play{s}, focus: n}
	var h huntWindow
	now := time.Now()
	b.ReportAllocs()
	for b.Loop() {
		h.observe(&p, now)
	}
}
