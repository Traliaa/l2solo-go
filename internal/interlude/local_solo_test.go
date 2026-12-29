//go:build localdev && botworldtest

package interlude

import (
	"context"
	"net"
	"testing"
	"time"
)

func TestLocalSoloPresence(t *testing.T) {
	db := botWorldDB(t, "TEST_SOLO_WORLD_DB")
	ctx := t.Context()
	g := huntFixture(t, db, 1, false)()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	listen := func() net.Listener {
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		must(err)
		t.Cleanup(func() { _ = ln.Close() })
		return ln
	}
	g.ln = listen()
	login := listen().Addr()
	t.Setenv("L2SOLO_LOCAL_BOT_GROUPS", "solo")
	if _, err := g.localGroups(&net.TCPAddr{IP: net.IPv4zero}); err == nil {
		t.Fatal("accepted non-loopback login")
	}
	// Even a disabled local account must carry the dedicated fixture marker.
	marker := func(value string) {
		_, err := db.ExecContext(ctx, "UPDATE player_accounts SET password_hash=$1 WHERE username='localbot1dps'", value)
		must(err)
	}
	marker("not-a-fixture")
	blocked, err := g.localGroups(login)
	must(err)
	probe, stop := context.WithTimeout(ctx, 2*time.Second)
	defer stop()
	if err = blocked(probe); err == nil || probe.Err() != nil || len(g.active) != 0 || len(g.chat) != 0 {
		t.Fatal("non-fixture account was not rejected cleanly", err)
	}
	marker("fixture")
	// Separate player session, never handed to the decision loop.
	sink := &packetSink{}
	observer := &play{ctx: ctx, game: g, user: "localbot1tank", stream: &stream{Conn: sink}}
	must(observer.list(ctx))
	must(observer.process(ctx, packet{13}.ints(0)))
	defer observer.leave()
	must(observer.process(ctx, packet{3}))
	sink.buf.Reset()
	syncPlayers(t, observer)
	peerPackets(t, observer)
	var id int32
	for range 2 {
		run, err := g.localGroups(login)
		must(err)
		live, cancel := context.WithTimeout(ctx, 5*time.Second)
		done := make(chan error, 1)
		go func() { done <- run(live) }()
		func() {
			defer func() { cancel(); must(<-done) }()
			for len(observer.peers) == 0 {
				if live.Err() != nil {
					t.Fatal("missing bot")
				}
				time.Sleep(time.Millisecond * 10)
				syncPlayers(t, observer)
			}
			frames := peerPackets(t, observer, 3)
			name, _ := readName(frames[0][21:])
			obj := int32(le.Uint32(frames[0][17:]))
			if name != "bot1dps" || obj == 0 || id != 0 && obj != id || len(observer.peers) != 1 {
				t.Fatal("wrong bot", name, obj)
			}
			id = obj
			duplicate, err := g.localGroups(login)
			must(err)
			if err = duplicate(live); err == nil {
				t.Fatal("duplicate account admitted")
			}
			// Stay connected across a full AI decision, without a second spawn.
			time.Sleep(220 * time.Millisecond)
			syncPlayers(t, observer)
			peerPackets(t, observer)
			clickPlayer(t, observer, id)
			if observer.target != id {
				t.Fatal("bot not selectable")
			}
			sink.buf.Reset()
		}()
		syncPlayers(t, observer)
		exit := peerPackets(t, observer, 0x2a, 0x12)
		if int32(le.Uint32(exit[1][1:])) != id || observer.target != 0 || len(observer.peers) != 0 || len(g.active) != 0 || len(g.chat) != 1 {
			t.Fatal("stale bot")
		}
		t.Log("CharInfo, target, clear target and DeleteObject", id)
	}

	t.Run("hunt", func(t *testing.T) { checkSoloHunt(t, g, observer) })
	t.Run("party", func(t *testing.T) { checkLocalPartner(t, g, observer) })
}

func checkSoloHunt(t *testing.T, g *Game, viewer *play) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	configureHunt(g, 1)
	g.npcs = cells{}
	for i, n := range g.mobiles {
		n.point = point{spawnX + 360 + int32(i)*350, spawnY, spawnZ}
		n.maxHP, n.hp = 190, 190
		n.respawn = time.Hour
		n.data.Groups = append(n.data.Groups, dropGroup{Chance: 100, Items: []dropEntry{{ID: 1060, Min: 1, Max: 1, Chance: 100}}})
		g.npcs[cellID(n.point)] = append(g.npcs[cellID(n.point)], n)
	}
	viewer.visible = nil
	must(viewer.syncNPCs())
	viewer.watchAnimations()
	sink := viewer.Conn.(*packetSink)
	sink.buf.Reset()
	w := localWorld{game: g, solo: true, parties: make([]botParty, 1)}
	defer func() { must(w.close(ctx)) }()
	must(w.enter(ctx))
	s := w.owned[0]
	id := s.actor.id
	potions := s.count(1060)
	syncPlayers(t, viewer)
	peerPackets(t, viewer, 3)
	clickPlayer(t, viewer, id)
	must(viewer.process(ctx, packet{0x38}.text("bot1dps, привет!").ints(0)))
	sink.buf.Reset()
	now := time.Now()
	drops := map[int32]int32{}
	picked := map[int32]bool{}
	dead := map[int32]bool{}
	targets := map[int32]bool{}
	moved, hit, counter, reply, stopped := false, false, false, false, false
	var asked, status bool
	for i := range 900 {
		now = now.Add(100 * time.Millisecond)
		must(w.pulse(now))
		must(viewer.syncNPCs())
		must(viewer.tick(now))
		syncPlayers(t, viewer)
		must(viewer.flushAnimations())
		for sink.buf.Len() > 0 {
			header := sink.buf.Next(2)
			if len(header) != 2 {
				t.Fatal("truncated packet")
			}
			size := int(le.Uint16(header)) - 2
			if size < 1 || size > sink.buf.Len() {
				t.Fatal("bad frame", size)
			}
			msg := packet(sink.buf.Next(size))
			field := func(i int) int32 { return int32(le.Uint32(msg[1+4*i:])) }
			switch msg[0] {
			case 1:
				if field(0) == id {
					moved = true
				}
			case 0x61:
				if field(0) == id && field(1) != spawnX {
					stopped = true
				}
			case 0x29:
				if field(0) == id {
					targets[field(1)] = true
				}
			case 5:
				if field(0) == id {
					hit = true
					if !targets[field(1)] || dead[field(1)] {
						t.Fatal("attack without target", field(1))
					}
				}
				if field(1) == id {
					counter = true
				}
			case 6:
				dead[field(0)] = true
			case 12:
				if !dead[field(0)] {
					t.Fatal("loot before death")
				}
				drops[field(1)] = field(2)
			case 13:
				if field(0) != id || drops[field(1)] == 0 || picked[field(1)] {
					t.Fatal("invalid pickup", field(0), field(1))
				}
				picked[field(1)] = true
			case 0x4a:
				_, rest := readText(msg[9:], 32)
				text, _ := readText(rest, 105)
				if field(0) == id && text == "В пути." {
					status = true
				}
				if field(0) == id && text == "Привет!" {
					reply = true
				}
			}
		}
		if moved && !asked {
			asked = true
			must(viewer.process(ctx, packet{0x38}.text("bot1dps статус").ints(0)))
		}
		if len(picked) == 4 {
			break
		}
		if i == 899 {
			t.Log("end", position(s.selected), s.health, s.speed(), s.target, len(s.seen), len(g.ground.items), s.count(57), s.count(1060), potions)
		}
	}
	t.Log("move stop attack retaliation reply", moved, stopped, hit, counter, reply, "targets", targets, "deaths", dead, "loot", drops, "pickups", picked)
	if !moved || !stopped || !hit || !counter || !reply || !status || len(targets) != 2 || len(dead) != 2 || len(picked) != 4 || len(g.ground.items) != 0 || s.count(57) != 14 || s.count(1060) != potions+2 || viewer.target != id {
		t.Fatal("incomplete hunt")
	}
	must(w.close(ctx))
	syncPlayers(t, viewer)
	peerPackets(t, viewer, 0x2a, 0x12)
	var coins, items int32
	must(g.db.QueryRowContext(ctx, "SELECT sum(quantity) FILTER (WHERE item_id=57),sum(quantity) FILTER (WHERE item_id=1060) FROM interlude_items WHERE character_id=$1", id).Scan(&coins, &items))
	if coins != 14 || items != potions+2 {
		t.Fatal("persistent loot", coins, items)
	}
}

func TestSoloObserverVisibility(t *testing.T) {
	viewer, bot := peerPair(t)
	n := &npc{id: 42, hp: 50, maxHP: 50, data: &npcData{Type: "Monster"}}
	bot.visible = map[int32]*npc{n.id: n}
	viewer.publishPeer()
	partner := testPartner(bot)
	bot.writes = &pulseWrites{solo: &soloControl{target: n, chat: partner.chat}}
	bot.target = n.id
	bot.publishPeer()
	viewer.visible = map[int32]*npc{}
	syncPlayers(t, viewer)
	peerPackets(t, viewer, 3)
	viewer.visible[n.id] = n
	syncPlayers(t, viewer)
	peerPackets(t, viewer, 0x29)
	delete(viewer.visible, n.id)
	syncPlayers(t, viewer)
	peerPackets(t, viewer, 0x2a)
	if bot.actor.view.Load().target != n.id {
		t.Fatal("observer changed shared target")
	}
	for _, msg := range []packet{
		packet{0x4a}.ints(1, 0).text("Fake").text("Two пати"),
		packet{0x4a}.ints(1, 0).text("One").text("Two пати")[:23],
		packet{0x4a}.ints(1, 0).text("One").text("Other привет"),
		packet{0x4a}.ints(1, 3).text("One").text("Two привет"),
		packet{0x4a}.ints(1, 0).text("One").text("Two //admin"),
	} {
		if err := bot.writes.solo.chat(bot, msg); err != nil {
			t.Fatal(err)
		}
	}
	if partner.dirty || bot.actor.pendingInvite.Load() {
		t.Fatal("invalid chat processed")
	}
	peerPackets(t, bot)
}

func TestSoloLootVisibility(t *testing.T) {
	viewer, bot := peerPair(t)
	bot.publishPeer()
	syncPlayers(t, viewer)
	peerPackets(t, viewer, 3)
	now := time.Now()
	g := viewer.game
	viewer.cell = cellID(position(viewer.selected))
	bot.cell = viewer.cell
	coin := &pile{id: 100, owner: bot.actor.id, item: 57, at: now, point: position(bot.selected), count: 7, duration: time.Minute}
	other := &pile{id: 101, owner: viewer.actor.id, item: 57, at: now, point: coin.point, count: 3, duration: time.Minute}
	g.ground.items = map[int32]*pile{100: coin, 101: other}
	w := localWorld{game: g, solo: true, owners: map[int32]*play{bot.actor.id: bot}}
	w.indexDrops(now)
	if bot.seen[100] != coin || bot.seen[101] != nil {
		t.Fatal("wrong drop owner")
	}
	if err := viewer.syncLoot(now); err != nil {
		t.Fatal(err)
	}
	peerPackets(t, viewer, 11, 11)
	if err := viewer.pick(100, now); err != nil {
		t.Fatal(err)
	}
	peerPackets(t, viewer, 0x47, 0x25)
	if coin.claimed || viewer.count(57) != 0 {
		t.Fatal("stole protected drop")
	}
	coin.claimed = true
	b := pulseWrites{solo: &soloControl{chat: new(localPartner).chat}, pickups: []pendingPickup{{s: bot, drop: coin}}}
	b.finishPickups(g, nil)
	if err := viewer.syncLoot(now); err != nil {
		t.Fatal(err)
	}
	peerPackets(t, viewer)
	if coin.claimed || coin.picker != nil || g.ground.items[100] != coin {
		t.Fatal("rollback reported pickup")
	}
}
