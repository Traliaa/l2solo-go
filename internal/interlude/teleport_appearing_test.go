package interlude

import (
	"fmt"
	"os"
	"testing"
	"time"

	"l2solo/internal/storage"
)

type arrivalSink struct {
	packetSink
	teleport, first, last time.Time
	seen                  map[int32]int
}

func (w *arrivalSink) Write(b []byte) (int, error) {
	switch b[2] {
	case 0x28:
		w.teleport = time.Now()
	case 0x16:
		w.last = time.Now()
		if w.first.IsZero() {
			w.first = w.last
		}
		w.seen[int32(le.Uint32(b[3:]))]++
	}
	return len(b), nil
}

func TestTeleportAppearing(t *testing.T) {
	root := os.Getenv("TEST_CT0_TRAVEL")
	if root == "" {
		root = os.Getenv("TEST_CT0_0127")
	}
	if root == "" || os.Getenv("TEST_QUEST404_DB") == "" {
		t.Skip("requires complete CT0 and disposable PostgreSQL")
	}
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	ctx, _, db, c := quest404Database(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err = db.ExecContext(ctx, "UPDATE interlude_characters SET pos_x=-84108,pos_y=244604,pos_z=-3728 WHERE object_id=$1", c.id)
	must(err)
	var ids [2]int32
	hasScroll := os.Getenv("TEST_CT0_TRAVEL") != "" || p.dwarves != nil && p.dwarves.pages[45] != nil
	if hasScroll {
		for i := range ids {
			must(db.QueryRowContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,7554,1) RETURNING object_id", c.id).Scan(&ids[i]))
		}
	}
	next := 0
	w := &arrivalSink{seen: map[int32]int{}}
	s := &play{game: &Game{gamePack: p, db: db, q: storage.New(db), reference: time.Now()}, user: c.owner, ctx: ctx, stream: &stream{Conn: w}}
	defer s.leave()
	send := func(b packet) { t.Helper(); must(s.process(ctx, b)); must(s.syncNPCs()) }
	must(s.list(ctx))
	send(packet{13}.ints(0))
	send(packet{3})
	check := func(label string, delay time.Duration, run func()) {
		t.Helper()
		*w = arrivalSink{seen: map[int32]int{}}
		run()
		if w.teleport.IsZero() {
			t.Fatal(label, "no teleport")
		}
		must(s.syncNPCs())
		if delay != 0 {
			time.Sleep(delay)
			must(s.syncNPCs())
		}
		early := len(w.seen)
		ack := time.Now()
		send(packet{0x30})
		send(packet{0x30})
		must(s.syncNPCs())
		t.Logf("%s 0x28→0x30=%s early=%d total=%d 0x30→first/last=%s/%s", label, ack.Sub(w.teleport), early, len(w.seen), w.first.Sub(ack), w.last.Sub(ack))
		if early != 0 || len(w.seen) == 0 || len(w.seen) != len(s.visible) {
			t.Error(label, "arrival snapshot", early, len(w.seen), len(s.visible))
		}
		for id := range s.visible {
			if w.seen[id] != 1 {
				t.Fatalf("%s npc %d sent %d times", label, id, w.seen[id])
			}
		}
	}
	gate := func() {
		for _, n := range s.visible {
			if n.data.ID == 30006 {
				s.target = n.id
				must(s.talk(n, 0))
				send(packet{0x21}.text(fmt.Sprintf("npc_%d_showTeleports", n.id)))
				send(packet{0x21}.text(fmt.Sprintf("npc_%d_teleport NORMAL 0", n.id)))
				return
			}
		}
		t.Fatal("missing Roxxy")
	}
	back := func() { must(s.travelNear(point{-84200, 244566, -3728}, 0)) }
	check("gate", 0, gate)
	check("travelNear", 250*time.Millisecond, back)
	check("gate", 250*time.Millisecond, gate)
	check("travelNear", 0, back)
	if hasScroll {
		scroll := func() {
			send(packet{0x14}.ints(ids[next], 0))
			next++
			if len(s.pending) == 0 {
				t.Fatal("no cast")
			}
			must(s.tick(s.pending[0].at))
		}
		check("gate", 0, gate)
		check("scroll", 250*time.Millisecond, scroll)
		check("gate", 250*time.Millisecond, gate)
		check("scroll", 0, scroll)
	}
	at := position(s.selected)
	check("same", 0, func() { must(s.travelTo(at, 0)) })
	adjacent := at
	adjacent.x += 2048
	check("adjacent", 0, func() { must(s.travelTo(adjacent, 0)) })
	check("return", 0, func() { must(s.travelTo(at, 0)) })
	// A missing Appearing must not strand the player. Advance the watchdog
	// instead of sleeping for a minute, then deliver a late acknowledgement.
	expected := len(s.visible)
	*w = arrivalSink{seen: map[int32]int{}}
	start := time.Now()
	must(s.travelTo(at, 0))
	must(s.syncNPCs())
	if s.arrival == nil || s.arrival.deadline.Before(start.Add(time.Minute)) || len(w.seen) != 0 {
		t.Fatal("watchdog not armed")
	}
	s.arrival.deadline = time.Now().Add(-time.Second)
	must(s.syncNPCs())
	send(packet{0x30})
	if len(w.seen) != expected || s.arrival != nil {
		t.Fatal("watchdog snapshot")
	}
	for _, count := range w.seen {
		if count != 1 {
			t.Fatal("duplicate after watchdog")
		}
	}
	check("revive", 0, func() { s.health = 0; send(packet{0x6d}.ints(0)) })
}

func TestTeleportSnapshot(t *testing.T) {
	n := &npc{id: 42, data: &npcData{Type: "Merchant"}}
	w := &arrivalSink{seen: map[int32]int{}}
	s := &play{inside: true, selected: &character{}, game: &Game{}, stream: &stream{Conn: w}}
	s.game.npcs = cells{cellID(n.point): {n}}
	syncView := func(want int) {
		t.Helper()
		if err := s.syncNPCs(); err != nil {
			t.Fatal(err)
		}
		if w.seen[n.id] != want {
			t.Fatal("NpcInfo count", w.seen, want)
		}
	}
	syncView(1)
	for range 2 {
		if err := s.send(s.teleportPacket(1, point{})); err != nil {
			t.Fatal(err)
		}
		syncView(1)
		if len(s.visible) != 0 {
			t.Fatal("stale NPC during map load")
		}
	}
	if s.arrival == nil || len(s.arrival.previous) != 1 {
		t.Fatal("lost prior view")
	}
	s.arrival.ready = true
	syncView(2)
	syncView(2)
}
