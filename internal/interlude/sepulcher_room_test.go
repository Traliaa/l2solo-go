package interlude

import (
	"encoding/json"
	"testing"
	"time"
)

func tombFixture() *Game {
	d := &dwarfPack{summons: map[int32]*npcData{}}
	for _, id := range []int32{31467, 31468, 18120, 18132} {
		def := &npcData{ID: id, Type: "Folk"}
		if id < 30000 {
			def.Type = "Monster"
			def.Stats.HP.Value = 100
		}
		d.summons[id] = def
	}
	for i, p := range tombBoxes {
		x, y := p.x, p.y
		d.sepulchers[i] = territory{Min: -7300, Max: -7100, Nodes: []xy{{x - 600, y - 600}, {x + 600, y - 600}, {x + 600, y + 600}, {x - 600, y + 600}}}
		for j := range 15 {
			id := int32(18132)
			if j == 0 {
				id = 18120
			}
			d.firstRoom[i] = append(d.firstRoom[i], tombSpawn{ID: id, X: x + int32(j), Y: y, Z: p.z})
		}
	}
	return &Game{gamePack: gamePack{dwarves: d}}
}

func TestTombClockAndTransfer(t *testing.T) {
	now := time.Date(2026, 1, 1, 23, 55, 42, 0, time.UTC)
	g := tombFixture()
	g.dwarves.managers = map[int32]map[string]string{31921: {}, 31922: {}, 31923: {}, 31924: {}}
	if err := g.initTombs(t.Context(), now); err != nil || g.sepulcherEntry.stage != nil {
		t.Fatal("incomplete scenario enabled", err)
	}
	e := &g.sepulcherEntry
	for i := range 4 {
		v := newTombVisit(31921+int32(i), now)
		r := v.room
		a := &participant{id: int32(i + 1)}
		v.actors = []*participant{a}
		r.state.Members = []int32{a.id}
		r.pending[a] = tombStarts[i]
		if e.claim(now, v) == nil {
			t.Fatal(i)
		}
		e.publish(r)
		if e.roomFor(a, now) != r || !r.until.Equal(now.Add(50*time.Minute)) {
			t.Fatal("wrong room", i)
		}
		if at, ok := r.arrive(g, a, now); !ok || at != tombStarts[i] {
			t.Fatal(at, ok)
		}
		if _, ok := r.arrive(g, a, now); ok {
			t.Fatal("second transfer")
		}
		reconnect := &participant{id: a.id}
		if e.roomFor(reconnect, now) != r {
			t.Fatal("lost membership")
		}
		if _, ok := r.arrive(g, reconnect, now); ok {
			t.Fatal("replayed after reconnect")
		}
		start := now.Add(5 * time.Minute)
		g.syncTombNPCs(r, start.Add(-time.Millisecond))
		if r.box != nil {
			t.Fatal("early chest")
		}
		g.syncTombNPCs(r, start)
		first := r.box
		g.syncTombNPCs(r, start)
		if first == nil || r.box != first || first.location() != tombBoxes[i] {
			t.Fatal("chest", i)
		}
	}
	if len(g.spirits.snapshot(now.Add(6*time.Minute))) != 4 {
		t.Fatal("room isolation")
	}
	end := now.Add(50 * time.Minute)
	if len(g.spirits.snapshot(end)) != 0 || e.roomFor(&participant{id: 1}, end) != nil {
		t.Fatal("expired room")
	}
}

func TestTombFirstWaveRestore(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 59, 0, 0, time.UTC)
	g := tombFixture()
	r := newTombVisit(31921, now).room
	r.state.Members = []int32{1, 2, 3, 4}
	now = now.Add(time.Minute)
	g.syncTombNPCs(r, now)
	advance := func(n *npc) {
		t.Helper()
		next, ok := r.transition(n, now)
		if !ok {
			t.Fatal("transition refused")
		}
		r.state = next
		g.syncTombNPCs(r, now)
		if _, ok := r.transition(n, now); ok {
			t.Fatal("duplicate event")
		}
	}
	advance(r.box)
	if len(g.spirits.snapshot(now)) != 15 {
		t.Fatal("first wave")
	}
	if _, ok := r.transition(&npc{tomb: r, data: g.dwarves.summons[18120]}, now); ok {
		t.Fatal("foreign spawn")
	}
	if _, ok := r.transition(r.mobs[0], r.until); ok {
		t.Fatal("late kill")
	}
	advance(r.mobs[1])
	if r.key != nil {
		t.Fatal("non-officer key")
	}
	advance(r.mobs[0])
	if r.key == nil || r.key.location() != r.mobs[0].location() {
		t.Fatal("officer chest")
	}
	old := r.key
	restore := func() {
		t.Helper()
		raw, err := json.Marshal(r.state)
		if err != nil {
			t.Fatal(err)
		}
		r = &tombRoom{hall: r.hall, until: r.until}
		g = tombFixture()
		if err := json.Unmarshal(raw, &r.state); err != nil || !r.valid(g.dwarves) {
			t.Fatal("invalid snapshot", err)
		}
		g.syncTombNPCs(r, now)
	}
	restore()
	if r.mobs[0] != nil || r.mobs[1] != nil || r.key == nil || len(g.spirits.snapshot(now)) != 14 {
		t.Fatal("resurrection or missing key")
	}
	if _, ok := r.transition(old, now); ok {
		t.Fatal("stale chest")
	}
	advance(r.key)
	restore()
	if !r.state.Taken || r.key != nil || len(g.spirits.snapshot(now)) != 13 {
		t.Fatal("key replay")
	}
	r.state.Members = []int32{1, 1}
	if r.valid(g.dwarves) {
		t.Fatal("duplicate member")
	}
}

func TestTombContendedClaim(t *testing.T) {
	var e tombEntry
	now := time.Now()
	v := newTombVisit(31921, now)
	v.actors = []*participant{{id: 1}}
	start := make(chan struct{})
	result := make(chan bool, 2)
	for range 2 {
		go func() { <-start; result <- e.claim(now, v) != nil }()
	}
	close(start)
	a, b := <-result, <-result
	if a == b {
		t.Fatal("expected exactly one reservation")
	}
}

func TestTombDisconnectBeforeTransfer(t *testing.T) {
	s, _ := peerPair(t)
	s.game.sepulcherEntry.stage = s.game.stageTomb
	s.actor.tombMoving = true
	s.move.dirty = true
	if err := s.savePosition(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.leave()
	if s.move.dirty {
		t.Fatal("logout would save stale position")
	}
}

func TestTombRejectCrossHallAndLateHits(t *testing.T) {
	g := tombFixture()
	now := time.Date(2026, 1, 1, 12, 59, 0, 0, time.UTC)
	a := &participant{id: 1}
	s := &play{game: g, selected: &character{PosX: tombBoxes[0].x, PosY: tombBoxes[0].y, PosZ: tombBoxes[0].z}}
	s.actor = a
	v := newTombVisit(31921, now)
	v.actors = []*participant{a}
	if g.sepulcherEntry.claim(now, v) == nil {
		t.Fatal("claim")
	}
	g.sepulcherEntry.publish(v.room)
	n := &npc{point: tombBoxes[0], tomb: v.room}
	if !s.inTombWith(n, now) {
		t.Fatal("own room")
	}
	n.point = tombBoxes[1]
	if s.inTombWith(n, now) {
		t.Fatal("monster outside room")
	}
	n.point = tombBoxes[0]
	if s.inTombWith(n, v.expires) {
		t.Fatal("expired hit")
	}
}

func TestTombSecondPollOnce(t *testing.T) {
	now := time.Unix(100, 0)
	st := tombRecord{Second: tombSecond{Round: 1, Dead: allBeetles, Check: now.UnixMilli(), GateUntil: 90000}}
	unexpected := func() bool { t.Fatal("unexpected repeat draw"); return false }
	if _, ok := st.poll(now.Add(-time.Millisecond), unexpected); ok {
		t.Fatal("early wave")
	}
	next, ok := st.poll(now, func() bool { return true })
	if !ok || next.Second.Round != 2 || next.Second.Dead != 0 || next.Second.Check != now.Add(5*time.Second).UnixMilli() || next.Second.GateUntil != st.Second.GateUntil {
		t.Fatal(next.Second)
	}
	if _, ok := next.poll(now.Add(time.Minute), unexpected); ok {
		t.Fatal("living beetles")
	}
	done, ok := st.poll(now, func() bool { return false })
	if !ok || !done.Second.Ready {
		t.Fatal(done.Second)
	}
	if _, ok := done.poll(now.Add(time.Minute), unexpected); ok {
		t.Fatal("second reward")
	}
}
