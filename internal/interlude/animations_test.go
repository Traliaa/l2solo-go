package interlude

import (
	"bytes"
	"io"
	"net"
	"sync"
	"testing"
	"time"
)

func animationFixture(t *testing.T) (*play, *play, *npc) {
	t.Helper()
	geo, err := parseRegion(flatMap(0))
	if err != nil {
		t.Fatal(err)
	}
	mods := &statMods{}
	n := &npc{id: 42, hp: 100, maxHP: 100, point: point{regionX + 104, regionY + 104, 0}, data: &npcData{Type: "Monster", Level: 11}}
	n.data.Stats.Defence.Physical = 76
	n.data.Stats.Attack.Speed = 300
	n.data.Stats.Attack.Reach = 40
	s := testFighter(gamePack{geo: geo, mods: mods, classes: roster{0: {hp: 100, pDef: 1000, mods: mods}}}, 0, n)
	s.selected.PosX -= 16
	s.game.visibility.publish(s.actor, &peerView{point: position(s.selected)})
	w := &play{inside: true, game: s.game, stream: &stream{Conn: &packetSink{}}, visible: map[int32]*npc{n.id: n}, selected: &character{ObjectID: 3, PosX: n.x, PosY: n.y}}
	w.enter()
	w.peers = map[int32]knownPeer{s.actor.id: {s.actor, s.actor.view.Load()}}
	s.watchAnimations()
	w.watchAnimations()
	t.Cleanup(s.leave)
	t.Cleanup(w.leave)
	return s, w, n
}

func TestAnimationLiveCombat(t *testing.T) {
	s, w, n := animationFixture(t)
	now := time.Now()
	equipTestWeapon(s, itemDef{mask: 16384})
	if err := s.strike(now, n, template{attack: 37, pSpeed: 500}, func(int32) int32 { return 0 }); err != nil {
		t.Fatal(err)
	}
	n.hate = map[*participant]int64{s.actor: 1}
	if err := s.respond(n, now); err != nil {
		t.Fatal(err)
	}
	if len(s.pending) != 2 || len(w.spectator.group.events) != 2 {
		t.Fatal("duplicate or missing attack", len(s.pending), len(w.spectator.group.events))
	}
	direct := peerPackets(t, s, 5, 5)
	if err := s.flushAnimations(); err != nil {
		t.Fatal(err)
	}
	peerPackets(t, s)
	key := gameKey{1, 2, 3, 15: 1}
	w.out = key
	if err := w.flushAnimations(); err != nil {
		t.Fatal(err)
	}
	if err := w.send(packet{37}); err != nil {
		t.Fatal(err)
	}
	reader := &stream{in: key}
	for _, expected := range append(direct, packet{37}) {
		got, err := reader.readFrom(&w.Conn.(*packetSink).buf)
		if err != nil || !bytes.Equal(got, expected) {
			t.Fatal("stream mismatch", err)
		}
	}
	if err := w.flushAnimations(); err != nil || w.Conn.(*packetSink).buf.Len() != 0 {
		t.Fatal("repeat", err)
	}
	if n.hp != 100 || w.health != 100 || len(w.pending) != 0 {
		t.Fatal("observer changed combat")
	}
}

func TestAnimationBoundaries(t *testing.T) {
	s, w, n := animationFixture(t)
	msg := packet{5}.ints(1, n.id)
	emit := func() { s.observeAttack(n, position(s.selected), n.point, msg) }
	flush := func(want ...byte) {
		t.Helper()
		if err := w.flushAnimations(); err != nil {
			t.Fatal(err)
		}
		peerPackets(t, w, want...)
	}
	emit()
	w.selected.PosX += 1024
	w.watchAnimations()
	emit()
	flush()
	s.observeAttack(n, position(w.selected), n.point, msg)
	flush(5)
	w.selected.PosX -= 1024
	w.watchAnimations()
	emit()
	w.visible[n.id] = &npc{id: n.id}
	flush()
	w.visible[n.id] = n
	emit()
	w.spectator.group.events[len(w.spectator.group.events)-1].at = time.Now().Add(-2 * time.Second)
	flush()
	emit()
	s.game.visibility.publish(s.actor, &peerView{generation: 1})
	flush()
	w.peers[s.actor.id] = knownPeer{s.actor, s.actor.view.Load()}
	emit()
	w.hp = map[int32]int32{n.id: 0}
	flush()
	w.hp = nil
	emit()
	delete(w.peers, s.actor.id)
	flush()
	w.peers[s.actor.id] = knownPeer{s.actor, s.actor.view.Load()}
	for range animationLimit + 1 {
		emit()
	}
	if len(w.spectator.group.events) != animationLimit {
		t.Fatal("unbounded")
	}
	if err := w.flushAnimations(); err != nil {
		t.Fatal(err)
	}
	if s.game.animations.dropped.Load() != 1 {
		t.Fatal("backpressure")
	}
	w.leave()
	emit()
	if w.spectator.group != nil {
		t.Fatal("stale registration")
	}
	s.leave()
	if len(w.game.animations.groups) != 0 {
		t.Fatal("empty sector retained")
	}
}

type animationShortWrite struct{ packetSink }

func (*animationShortWrite) Write(data []byte) (int, error) { return len(data) - 1, nil }

func TestAnimationConcurrent(t *testing.T) {
	s, w, n := animationFixture(t)
	emit := func() { s.observeAttack(n, n.point, n.point, packet{5}.ints(1, n.id)) }
	var wg sync.WaitGroup
	wg.Go(func() {
		for range 1000 {
			emit()
		}
	})
	for i := range 200 {
		w.selected.PosX = n.x + int32(i%2)*64
		w.watchAnimations()
		if err := w.flushAnimations(); err != nil {
			t.Fatal(err)
		}
		if i%4 == 0 {
			w.stopAnimations()
		}
	}
	wg.Wait()
	w.watchAnimations()
	emit()
	w.Conn = &animationShortWrite{}
	if err := w.flushAnimations(); err != io.ErrShortWrite {
		t.Fatal("short write", err)
	}
}

func TestAnimationLogIndependentCursors(t *testing.T) {
	var h animationHub
	log := &animationLog{readers: 2}
	fast, slow := &spectator{group: log}, &spectator{group: log}
	read := func(q *spectator, first, count int) {
		t.Helper()
		buf := h.take(q)
		if count == 0 {
			if buf != nil {
				t.Fatal("replayed packet")
			}
			return
		}
		if buf == nil || len(buf.events) != count {
			t.Fatal("wrong number of events")
		}
		for i, e := range buf.events {
			if e.generation != uint64(first+i) {
				t.Fatal("wrong event order", i, e.generation)
			}
		}
		clear(buf.events)
		animationBuffers.Put(buf)
	}
	for i := range animationLimit + 3 {
		log.add(&animation{generation: uint64(i)})
		if i == animationLimit-1 {
			read(fast, 0, animationLimit)
		}
	}
	read(fast, animationLimit, 3)
	read(fast, 0, 0)
	read(slow, 3, animationLimit)
	if len(log.events) != 0 || h.dropped.Load() != 3 {
		t.Fatal("incorrect overflow or retained events")
	}
	log.add(&animation{generation: 10})
	h.detach(slow)
	read(fast, 10, 1)
	if len(log.events) != 0 {
		t.Fatal("disconnected reader blocked cleanup")
	}
}

// No manual drain here. The idle game loop must deliver a real strike to
// another session even if that client never sends a movement command.
func TestAnimationIdleSession(t *testing.T) {
	s, w, n := animationFixture(t)
	w.cell = cellID(position(w.selected))
	w.game.npcs = cells{w.cell: {n}}
	server, client := net.Pipe()
	end := time.Now().Add(4 * time.Second)
	if err := server.SetDeadline(end); err != nil {
		t.Fatal(err)
	}
	if err := client.SetDeadline(end); err != nil {
		t.Fatal(err)
	}
	key := gameKey{4, 5, 6, 15: 1}
	w.stream = &stream{Conn: server, out: key}
	dst := &stream{Conn: client, in: key}
	if err := s.strike(time.Now(), n, template{attack: 37, pSpeed: 500}, func(int32) int32 { return 0 }); err != nil {
		t.Fatal(err)
	}
	want := peerPackets(t, s, 5)[0]
	done := make(chan error, 1)
	go func() { _, err := w.readFrom(routeReader{w, end}); done <- err }()
	defer func() { _ = client.Close(); _ = server.Close(); <-done }()
	got, err := dst.read()
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("observer packet %x want %x (%v)", got, want, err)
	}
}

func TestAnimationGuardPetVisibility(t *testing.T) {
	s, w, n := animationFixture(t)
	const pet = 0x28000001
	n.castleGuard = true
	live := &peerView{pet: petView{id: pet}}
	for _, tc := range []struct {
		name           string
		known, current *peerView
		hideGuard      bool
	}{
		{"present", live, live, false},
		{"unknown", &peerView{}, live, false},
		{"recalled", live, &peerView{}, false},
		{"replaced", live, &peerView{pet: petView{id: pet + 1}}, false},
		{"dead", live, &peerView{pet: petView{id: pet}, petDead: true}, false},
		{"known dead", &peerView{pet: petView{id: pet}, petDead: true}, live, false},
		{"hidden guard", live, live, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s.game.visibility.publish(s.actor, live)
			w.peers[s.actor.id] = knownPeer{s.actor, tc.known}
			s.queueVisualAt(n.point, n.point, &animation{mob: n, guardPet: pet, msg: packet{0x48}.ints(n.id, pet, 4026), launch: packet{0x76}.ints(n.id, 4026, 1, 1, pet)})
			s.game.visibility.publish(s.actor, tc.current)
			if tc.hideGuard {
				delete(w.visible, n.id)
				defer func() { w.visible[n.id] = n }()
			}
			for _, p := range []*play{s, w} {
				if err := p.flushAnimations(); err != nil {
					t.Fatal(err)
				}
				if p == w && tc.name == "present" {
					peerPackets(t, p, 0x48, 0x76)
				} else {
					peerPackets(t, p)
				}
			}
		})
	}
}
