package interlude

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"l2solo/internal/login"
	"l2solo/internal/storage"
)

// Exercise the normal game connection with a disposable directory identity.
// No client installation, production accounts or external listener required.
func testTrioClient(t *testing.T, base *Game) {
	ctx, cancel := context.WithTimeout(t.Context(), 65*time.Second)
	defer cancel()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	g := &Game{autoLoot: true, db: base.db, q: base.q, reference: base.reference, active: map[string]bool{}, pending: map[string]pass{}}
	g.geo = base.geo
	g.kits = map[int32]json.RawMessage{0: json.RawMessage("[]")}
	g.mods = &statMods{}
	g.classes = fixtureRoster()
	f := base.classes[0]
	f.mods = g.mods
	f.pAtk, f.pDef, f.pSpeed = 50, 50, 450
	g.classes[0] = f
	mixed := os.Getenv("TEST_TRIO_MIXED") == "1"
	if mixed {
		mixedTemplates(g, f)
	}
	g.defs = itemDefs{57: {slot: -1, stackable: true}}
	site := point{-71054, 258267, -3104}
	n := &npc{id: 810000, point: site, hp: 350, maxHP: 350, respawn: 3 * time.Second, data: &npcData{Type: "Monster", Level: 1}}
	n.data.Stats.Defence.Physical = 50
	n.data.Stats.Defence.Magic = 50
	a := &n.data.Stats.Attack
	a.Power, a.Speed, a.Reach = 4, 500, 90
	n.data.Reward.XP, n.data.Reward.SP = 1000, 100
	n.data.Groups = []dropGroup{{Chance: 100, Items: []dropEntry{{ID: 57, Min: 7, Max: 7, Chance: 100}}}}
	g.npcs = cells{cellID(site): {n}}
	g.mobiles = []*npc{n}
	const user = "world1_trio_11"
	ident := storage.DirectoryAccessParams{Username: user}
	must(g.db.QueryRowContext(ctx, "SELECT revision FROM player_accounts WHERE username=$1", user).Scan(&ident.Revision))
	dir, err := login.ResumeDirectory(ctx, g.db, ident)
	must(err)
	rows, err := dir.Servers(ctx)
	must(err)
	g.server = rows[0]
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	must(err)
	defer func() { _ = ln.Close() }()
	var client stream
	handlerDone := true
	done := make(chan error, 1)
	defer func() {
		if handlerDone {
			return
		}
		_ = client.Close()
		if err := <-done; err != nil {
			t.Error("connection", err)
		}
	}()
	read := func() packet { t.Helper(); b, e := client.read(); must(e); return b }
	wait := func(op byte) packet {
		t.Helper()
		for {
			p := read()
			if p[0] == op {
				return p
			}
		}
	}
	connect := func() {
		t.Helper()
		var key [8]byte
		ticket := g.Issue(user, dir, key[:])
		if len(ticket) != 9 || ticket[0] != 7 {
			t.Fatal("missing ticket")
		}
		c, err := net.DialTimeout("tcp4", ln.Addr().String(), time.Second)
		must(err)
		client = stream{Conn: c}
		server, err := ln.Accept()
		must(err)
		handlerDone = false
		go func() { err := g.handle(ctx, server, &connectionTrace{}); _ = server.Close(); done <- err }()
		must(c.SetDeadline(time.Now().Add(30 * time.Second)))
		must(client.send(packet{0}.ints(746)))
		hello := wait(0)
		k := gameKey{8: 0xc8, 0x27, 0x93, 0x01, 0xa1, 0x6c, 0x31, 0x97}
		copy(k[:8], hello[2:10])
		client.in, client.out = k, k
		auth := append(packet{8}.text(user), ticket[5:]...)
		auth = append(auth, ticket[1:5]...)
		must(client.send(append(auth, key[:]...)))
		wait(0x13)
		must(client.send(packet{13}.ints(0)))
		wait(0x15)
		must(client.send(packet{3}))
		wait(4)
	}
	connect()
	empty := packet{0x45}.ints(0)
	if p := wait(0x45); !bytes.Equal(p, empty) {
		t.Fatalf("initial shortcuts %x", p)
	}
	for range 2 {
		must(client.send(packet{0xcd}))
		if p := wait(0x9d); !bytes.Equal(p, packet{0x9d}.ints(1665).bytes(0)) {
			t.Fatalf("world map %x", p)
		}
	}
	must(client.send(packet{0x57}.ints(0)))
	for range 3 {
		if p := wait(0x6e); len(p) < 3 || p[1] != 1 {
			t.Fatalf("board %x", p)
		}
	}
	must(client.send(packet{0x1b}.ints(2)))
	if p := wait(0x2d); len(p) != 9 || le.Uint32(p[5:]) != 2 {
		t.Fatalf("gesture %x", p)
	}
	must(client.send(packet{0x33}.ints(3, 12, 0, 0)))
	if p := wait(0x44); !bytes.Equal(p, packet{0x44}.ints(3, 12, 0, 1)) {
		t.Fatalf("registered shortcut %x", p)
	}
	must(client.send(packet{0x35}.ints(12)))
	if p := wait(0x45); !bytes.Equal(p, empty) {
		t.Fatalf("deleted shortcut %x", p)
	}
	// Select through Action before enabling the bots. A single click must
	// show the mob without starting a fight.
	must(client.send(packet{4}.ints(n.id, 0, 0, 0).bytes(0)))
	if p := wait(0xa6); len(p) < 5 || int32(le.Uint32(p[1:])) != n.id || n.health(time.Now(), 0) != n.maxHP {
		t.Fatal("target selection")
	}
	_, err = g.db.ExecContext(ctx, `UPDATE bot_profile SET revision=revision+1,settings='{"BotPopulation.enabled":"true","BotPopulation.maxPlayingPopulation":"3"}' WHERE server_id=1`)
	must(err)
	stopped := make(chan error, 1)
	go func() { stopped <- (&worldTrio{g: g}).run(ctx) }()
	defer func() {
		cancel()
		if e := <-stopped; e != nil {
			t.Error("trio", e)
		}
	}()
	ids := map[int32]string{}
	for len(ids) < 3 {
		p := wait(3)
		name, _ := readText(p[21:], 32)
		ids[int32(le.Uint32(p[17:]))] = name
	}
	t.Log("visible", ids)
	snapshot := g.Observe()
	if snapshot.Online != 1 || snapshot.Bots != 3 {
		t.Fatal("observer counts", snapshot.Online, snapshot.Bots)
	}
	t.Log("observer", snapshot.Online, snapshot.Bots)
	if os.Getenv("L2SOLO_BARTZ_CHAT") == "1" {
		must(client.send(packet{0x38}.text("AldenVale, команды").ints(0)))
		for {
			msg := wait(0x4a)
			if ids[int32(le.Uint32(msg[1:]))] != "AldenVale" {
				continue
			}
			name, tail := readText(msg[9:], 32)
			reply, _ := readText(tail, 105)
			if name != "AldenVale" || le.Uint32(msg[5:]) != 0 || !strings.HasPrefix(reply, "[Бот] ") || !strings.Contains(reply, "пати") {
				t.Fatal("unexpected hunter reply", name, reply)
			}
			t.Log("local chat", reply)
			break
		}
	}
	must(client.send(packet{0x38}.text("AldenVale, пати").ints(0)))
	invite := wait(0x39)
	if name, _ := readText(invite[1:], 32); name != "AldenVale" {
		t.Fatal("wrong inviter", name)
	}
	must(client.send(packet{0x2a}.ints(1)))
	if p := wait(0x4e); le.Uint32(p[9:]) != 3 {
		t.Fatal("wrong roster")
	}
	must(client.send(packet{0x38}.text("AldenVale, статус").ints(3)))
	var replied, hit, magic bool
	for !replied || !hit || mixed && !magic {
		p := read()
		switch p[0] {
		case 0x4a:
			if ids[int32(le.Uint32(p[1:]))] == "AldenVale" && le.Uint32(p[5:]) == 3 {
				_, rest := readText(p[9:], 32)
				text, _ := readText(rest, 105)
				t.Log(text)
				replied = text != ""
			}
		case 0x48:
			if len(p) >= 17 && ids[int32(le.Uint32(p[1:]))] == "BrinaVale" && int32(le.Uint32(p[5:])) == n.id && le.Uint32(p[9:]) == 1177 {
				magic = true
				t.Log("guest observed Wind Strike")
			}
		case 5:
			hit = hit || ids[int32(le.Uint32(p[1:]))] != "" && int32(le.Uint32(p[5:])) == n.id
		}
	}
	t.Log("attack observed")
	var previous int64
	for {
		chars, err := g.q.InterludeCharacters(ctx, user)
		must(err)
		var adena int
		must(g.db.QueryRowContext(ctx, "SELECT COALESCE(sum(quantity),0) FROM interlude_items WHERE item_id=57").Scan(&adena))
		if previous == 0 && adena == 7 && chars[0].Xp > 0 {
			previous = chars[0].Xp
		}
		if previous > 0 && chars[0].Xp > previous && chars[0].Sp > 0 && adena == 14 {
			t.Log("collected adena", adena)
			t.Log("guest rewards", chars[0].Xp, chars[0].Sp)
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if os.Getenv("L2SOLO_BARTZ_TALK") == "1" {
		must(client.send(packet{0x38}.text("AldenVale, кто пл?").ints(0)))
		for {
			msg := wait(0x4a)
			if ids[int32(le.Uint32(msg[1:]))] != "AldenVale" {
				continue
			}
			name, tail := readText(msg[9:], 32)
			line, _ := readText(tail, 105)
			if name != "AldenVale" || le.Uint32(msg[5:]) != 0 || line != "[Бот] Я веду группу." {
				t.Fatal("leader reply", name, line)
			}
			t.Log("leader reply", name, line)
			break
		}
	}
	if os.Getenv("TEST_TRIO_RESET") == "1" {
		// Reset the TCP connection without LeaveParty or Logout.
		must(client.Conn.(*net.TCPConn).SetLinger(0))
		must(client.Close())
		select {
		case e := <-done:
			handlerDone = true
			var op *net.OpError
			if !errors.As(e, &op) || op.Timeout() {
				t.Fatalf("expected transport failure, got %v", e)
			}
		case <-ctx.Done():
			t.Fatal("session cleanup timeout")
		}
		snap := g.Observe()
		if snap.Online != 0 || snap.Bots != 3 {
			t.Fatal("stale connection", snap)
		}
		g.mu.Lock()
		valid := !g.active[user] && len(g.chat) == 3
		var roster *partyRoster
		for a := range g.chat {
			r := a.roster()
			valid = valid && a.mapBot && r != nil && len(r.members) == 3 && (roster == nil || roster == r)
			roster = r
		}
		g.mu.Unlock()
		if !valid {
			t.Fatal("stale guest in bot roster")
		}
		rewards := func() (bots, guest int64) {
			must(g.db.QueryRowContext(ctx, `SELECT sum(xp) FILTER (WHERE owner_name IN ('world1_trio_1','world1_trio_2','world1_trio_3')),sum(xp) FILTER (WHERE owner_name=$1) FROM interlude_characters`, user).Scan(&bots, &guest))
			return
		}
		base, guest := rewards()
		for {
			select {
			case <-ctx.Done():
				t.Fatal("no progress after reset")
			case <-time.After(100 * time.Millisecond):
				bots, current := rewards()
				if current != guest {
					t.Fatal("disconnected guest rewarded")
				}
				if bots > base {
					t.Log("TCP reset: three bots continued, XP delta", bots-base, "guest XP", guest)
					testGuestReconnect(t, g, n, guest, connect, &client, read)
					return
				}
			}
		}
	}
	must(client.send(packet{0x2b}))
	wait(0x50)
	must(client.send(packet{0x38}.text("AldenVale, пати").ints(0)))
	wait(0x39)
	must(client.send(packet{0x2a}.ints(0)))
	t.Log("left and declined repeat invitation")
	must(client.send(packet{9}))
	wait(0x7e)
}

func TestTrioThreatRank(t *testing.T) {
	var team huntingParty
	group := &partyRoster{}
	for i := range 3 {
		a := &participant{id: int32(i + 1)}
		s := new(play)
		s.actor = a
		team.members = append(team.members, s)
		group.members = append(group.members, a)
		a.party.Store(group)
	}
	guest := &participant{id: 4}
	guest.party.Store(group)
	group.members = append(group.members, guest)
	outsider := &participant{id: 5}
	if team.threatRank(outsider) != 0 || team.threatRank(nil) != 1 || team.threatRank(team.members[2].actor) != 2 || team.threatRank(guest) != 3 {
		t.Fatal("wrong guest protection priority")
	}
	team.members[0].actor.party.Store(nil)
	if team.threatRank(team.members[0].actor) != 2 || team.threatRank(outsider) != 0 {
		t.Fatal("solo targeting")
	}
	team.members[0].actor.party.Store(group)
	guest.party.Store(nil)
	if team.threatRank(guest) != 0 {
		t.Fatal("former guest still protected")
	}
}
