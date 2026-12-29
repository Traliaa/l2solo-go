package interlude

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestPartyProtocol(t *testing.T) {
	a, b := peerPair(t)
	g := a.game
	now := time.Now()
	a.publishPeer()
	b.publishPeer()
	invite := func(s *play, name string, mode int32) bool {
		return g.partyRequest(s.actor, packet{0x29}.text(name).ints(mode), now)
	}
	answer := func(s *play, at time.Time, yes int32) bool {
		return g.partyRequest(s.actor, packet{0x2a}.ints(yes), at)
	}
	if invite(a, "One", 1) || invite(a, "Two", 5) || !invite(a, "two", 3) || invite(a, "Two", 1) || answer(b, now.Add(15*time.Second), 1) {
		t.Fatal("invalid invitation or deadline")
	}
	if !invite(a, "Two", 1) || !answer(b, now, 0) || a.actor.party.Load() != nil {
		t.Fatal("decline")
	}
	if !invite(a, "Two", 4) || !answer(b, now, 1) || answer(b, now, 1) {
		t.Fatal("join")
	}
	if err := a.partyTick(now); err != nil {
		t.Fatal(err)
	}
	frames := peerPackets(t, a, 0x4e, 0xa7)
	if le.Uint32(frames[0][5:]) != 4 || le.Uint32(frames[0][9:]) != 1 || le.Uint32(frames[0][13:]) != 2 {
		t.Fatal("party window")
	}
	b.health -= 10
	b.publishPeer()
	if err := a.partyTick(now); err != nil {
		t.Fatal(err)
	}
	peerPackets(t, a, 0x52)
	members := []*play{a, b}
	for i := 3; i <= 10; i++ {
		name := fmt.Sprintf("Member%d", i)
		c := &play{inside: true, game: g, selected: &character{Name: name, ObjectID: int32(i)}, stream: &stream{Conn: &packetSink{}}}
		c.enter()
		t.Cleanup(c.leave)
		c.publishPeer()
		if invite(b, name, 2) || invite(a, name, 2) != (i <= 9) {
			t.Fatal("leader or cap", i)
		}
		if i < 10 && !answer(c, now, 1) {
			t.Fatal("member", i)
		}
		members = append(members, c)
	}
	if err := b.process(context.Background(), packet{0x38}.text("hello").ints(3)); err != nil {
		t.Fatal(err)
	}
	if len(members[9].inbox) != 0 || len(members[8].inbox) != 2 {
		t.Fatal("party chat isolation")
	}
	if g.partyRequest(b.actor, packet{0x2c}.text("One"), now) || !g.partyRequest(a.actor, packet{0x2c}.text("Member9"), now) || members[8].actor.party.Load() != nil {
		t.Fatal("kick")
	}
	transfer := func(s *play, name string) {
		t.Helper()
		if err := s.process(context.Background(), packet{0xd0}.short(4).text(name)); err != nil {
			t.Fatal(err)
		}
	}
	transfer(a, "Member3")
	if a.actor.party.Load().members[0] != members[2].actor {
		t.Fatal("leader transfer")
	}
	transfer(members[2], "One")
	a.leave()
	if b.actor.party.Load().members[0] != b.actor {
		t.Fatal("succession")
	}
	if !g.partyRequest(b.actor, packet{0x2b}, now) || members[2].actor.party.Load() != nil {
		t.Fatal("disband")
	}
}
func TestPartyInviteRace(t *testing.T) {
	a, b := peerPair(t)
	var wg sync.WaitGroup
	for _, s := range []*play{a, b} {
		wg.Go(func() {
			other := a
			if s == a {
				other = b
			}
			for range 100 {
				s.game.partyRequest(s.actor, packet{0x29}.text(other.actor.name).ints(1), time.Now())
				s.game.partyRequest(s.actor, packet{0x2a}.ints(1), time.Now())
			}
		})
	}
	wg.Wait()
	if a.actor.party.Load() == nil || a.actor.party.Load() != b.actor.party.Load() {
		t.Fatal("split membership")
	}
}
func TestPartyShares(t *testing.T) {
	a, b := peerPair(t)
	r := &partyRoster{members: []*participant{a.actor, b.actor}}
	set := func(s *play, l, x int32, dead bool) {
		s.actor.here.Store(&presence{point{x: x}, l})
		s.actor.publishView(&peerView{level: l, dead: dead})
		s.actor.party.Store(r)
	}
	set(a, 40, 0, false)
	set(b, 20, 1499, false)
	n := &npc{data: &npcData{Level: 40}}
	n.damage = map[*participant]int64{a.actor: 50}
	n.data.Reward.XP = 1000
	n.data.Reward.SP = 100
	shares, _ := n.split()
	if len(shares) != 2 || shares[0].xp != 880 || shares[1].xp != 220 || shares[1].sp != 22 {
		t.Fatal(shares)
	}
	for _, x := range []struct {
		l, pos int32
		dead   bool
	}{{19, 0, false}, {20, 1500, false}, {20, 0, true}} {
		set(b, x.l, x.pos, x.dead)
		v, _ := n.split()
		if len(v) != 1 || v[0].xp != 1000 {
			t.Fatal(x, v)
		}
	}
	n.data.Level = 29
	if v, _ := n.split(); len(v) != 0 {
		t.Fatal("level gap", v)
	}
}
func TestPartyLootModes(t *testing.T) {
	a, b := &lootRecipient{}, &lootRecipient{}
	group := []*lootRecipient{a, b}
	draw := func(n int) int { return n - 1 }
	for mode := int32(0); mode <= 4; mode++ {
		for _, spoil := range []bool{false, true} {
			cursor := 0
			m := partyAllocation(group, a, mode, &cursor, 1, 1, itemDef{}, spoil, draw)
			if (m[b] == 1) != (mode != 0 && (!spoil || mode == 2 || mode == 4)) {
				t.Fatal(mode, spoil, m)
			}
			if mode >= 3 && partyAllocation(group, a, mode, &cursor, 1, 1, itemDef{}, false, draw)[a] != 1 && m[b] == 1 {
				t.Fatal("turn")
			}
		}
	}
	c := 0
	m := partyAllocation(group, a, 0, &c, 57, 3, itemDef{}, false, draw)
	if m[a] != 1 || m[b] != 2 {
		t.Fatal("remainder")
	}
}
