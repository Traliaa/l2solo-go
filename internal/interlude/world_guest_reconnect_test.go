package interlude

import (
	"testing"
	"time"
)

// Run only after the previous TCP handler has exited and the bots have
// earned XP without the guest. Keep the same world and party running.
func testGuestReconnect(t *testing.T, g *Game, n *npc, previous int64, connect func(), client *stream, read func() packet) {
	t.Helper()
	const user = "world1_trio_11"
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	send := func(msg packet) { t.Helper(); must(client.send(msg)) }
	wait := func(op byte) packet {
		t.Helper()
		for {
			p := read()
			if p[0] == op {
				return p
			}
			if p[0] == 0x39 || p[0] == 0x4e {
				t.Fatalf("unrequested party packet %x waiting for %x", p, op)
			}
		}
	}
	rewards := func() (int64, int32) {
		rows, err := g.q.InterludeCharacters(t.Context(), user)
		must(err)
		return rows[0].Xp, rows[0].Sp
	}
	connect()
	if snap := g.Observe(); snap.Online != 1 || snap.Bots != 3 {
		t.Fatal("reconnect", snap)
	}
	ask := func() {
		send(packet{0x38}.text("AldenVale, пати").ints(0))
		if name, _ := readText(wait(0x39)[1:], 32); name != "AldenVale" {
			t.Fatal("wrong inviter", name)
		}
	}
	ask()
	send(packet{0x2a}.ints(0))
	// Allow the leader multiple ticks, then use an ordered reply as a barrier.
	time.Sleep(650 * time.Millisecond)
	send(packet{0xcd})
	wait(0x9d)
	g.mu.Lock()
	valid := g.active[user] && len(g.chat) == 4
	for a := range g.chat {
		if !a.mapBot {
			valid = valid && a.roster() == nil && a.invite == nil && !a.pendingInvite.Load()
		}
	}
	g.mu.Unlock()
	if !valid {
		t.Fatal("invitation survived decline")
	}
	xp, sp := rewards()
	if xp != previous {
		t.Fatal("reward while absent", xp, previous)
	}
	ask()
	send(packet{0x2a}.ints(1))
	if p := wait(0x4e); len(p) < 13 || le.Uint32(p[9:]) != 3 {
		t.Fatal("bad party on rejoin")
	}
	g.mu.Lock()
	valid = g.active[user] && len(g.chat) == 4
	for a := range g.chat {
		r := a.roster()
		valid = valid && r != nil && len(r.members) == 4
		if r != nil {
			for _, m := range r.members {
				valid = valid && g.chat[m] != nil && m.roster() == r
			}
		}
	}
	g.mu.Unlock()
	if !valid {
		t.Fatal("stale roster")
	}
	// The level-one party has four equal shares, a 30% bonus and no overhit.
	deadline := time.Now().Add(12 * time.Second)
	for time.Now().Before(deadline) {
		now, points := rewards()
		if now > xp {
			if now-xp != 325 || points-sp != 33 {
				t.Fatal("wrong single kill share", now-xp, points-sp)
			}
			t.Log("TCP rejoin after refusal, single share", now-xp, points-sp, "mob", n.id)
			send(packet{9})
			wait(0x7e)
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("no reward after rejoin")
}
