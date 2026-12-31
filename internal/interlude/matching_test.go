package interlude

import (
	"context"
	"golang.org/x/time/rate"
	"l2solo/internal/storage"
	"testing"
	"time"
)

func TestCommandChannel(t *testing.T) {
	a, b := peerPair(t)
	g := a.game
	join := func(id int32, name string) *play {
		s := &play{inside: true, game: g, selected: &character{Name: name, ObjectID: id}, stream: &stream{Conn: &packetSink{}}}
		s.enter()
		t.Cleanup(s.leave)
		return s
	}
	c, d := join(3, "Three"), join(4, "Four")
	request := func(s *play, p packet) {
		t.Helper()
		if err := s.process(context.Background(), p); err != nil {
			t.Fatal(err)
		}
	}
	for _, pair := range [][2]*play{{a, b}, {c, d}} {
		request(pair[0], packet{0x29}.text(pair[1].actor.name).ints(1))
		request(pair[1], packet{0x2a}.ints(1))
	}
	ex := func(i uint16) packet { return packet{0xd0}.short(i) }
	invite := ex(13).text("Four")
	request(a, invite)
	if c.actor.invite != nil {
		t.Fatal("missing rights")
	}
	a.bags = map[int32]bag{1: {{InterludeItem: storage.InterludeItem{ItemID: 8871, Quantity: 1, EquippedSlot: -1}}}}
	// Exercise the roster state machine separately from PostgreSQL authorization.
	if !g.match(a.actor, 13, invite[3:], time.Now(), canInviteMPCC(storage.MPCCRightsRow{Guide: a.count(8871) > 0})) {
		t.Fatal("invite")
	}
	// A positive response must consume the invitation even when the
	// leader has lost authorization while the guest was deciding.
	if g.match(c.actor, 14, packet{}.ints(1), time.Now(), false) || a.actor.cc != nil || c.actor.cc != nil || a.actor.invite != nil || c.actor.invite != nil {
		t.Fatal("accepted or retained a revoked invitation")
	}
	if !g.match(a.actor, 13, invite[3:], time.Now(), true) {
		t.Fatal("reinvite")
	}
	request(c, packet{0x2a}.ints(1))
	if !g.match(c.actor, 14, packet{}.ints(1), time.Now(), true) {
		t.Fatal("accept")
	}
	if c.actor.cc == nil || a.actor.cc != d.actor.cc || a.count(8871) != 1 || !a.actor.roster().contains(4) {
		t.Fatal("join")
	}
	n := &npc{data: &npcData{Level: 20}}
	n.damage = map[*participant]int64{a.actor: 50, c.actor: 50}
	n.data.Reward.XP = 1000
	for _, s := range []*play{a, b, c, d} {
		s.actor.here.Store(&presence{level: 20})
		s.actor.publishView(&peerView{level: 20})
	}
	shares, _ := n.split()
	if len(shares) != 4 {
		t.Fatal("command channel participants", shares)
	}
	for _, v := range shares {
		if v.xp != 325 {
			t.Fatal("shared XP", v)
		}
	}
	if g.groupChat(b.actor, 16, packet{1}) || g.groupChat(c.actor, 15, packet{1}) || !g.groupChat(c.actor, 16, packet{1}) {
		t.Fatal("chat rights")
	}
	for len(a.inbox) > 0 {
		<-a.inbox
	}
	c.flood = rate.NewLimiter(rate.Inf, 1)
	request(c, packet{0x38}.text("channel").ints(16))
	if len(a.inbox) != 1 || (<-a.inbox)[0] != 0x4a {
		t.Fatal("channel chat not delivered")
	}
	request(c, packet{0x38}.text("party").ints(3))
	if len(a.inbox) != 0 {
		t.Fatal("party chat leaked into command channel")
	}
	request(a, packet{0xaa}.ints(97))
	request(a, ex(38).ints(3))
	if len(a.inbox) != 2 || le.Uint16((<-a.inbox)[1:]) != 0x30 || le.Uint16((<-a.inbox)[1:]) != 0x4a {
		t.Fatal("channel info")
	}
	request(a, ex(4).text("Two"))
	if !g.groupChat(b.actor, 15, packet{1}) || g.groupChat(a.actor, 15, packet{1}) {
		t.Fatal("transfer")
	}
	request(c, packet{0xaa}.ints(93))
	if a.actor.cc == nil {
		t.Fatal("foreign disband")
	}
	request(c, packet{0xaa}.ints(96))
	if a.actor.cc != nil || d.actor.cc != nil || a.actor.roster().contains(4) {
		t.Fatal("leave")
	}
}
func TestPartyMatching(t *testing.T) {
	a, b := peerPair(t)
	g := a.game
	for _, s := range []*play{a, b} {
		s.actor.here.Store(&presence{level: 25})
	}
	now := time.Now()
	call := func(s *play, op uint16, p packet) bool { return g.match(s.actor, op, p, now, false) }
	cfg := packet{}.ints(0, 0, 0)
	create := packet{}.ints(0, 9, 20, 30, 1).text("Raid")
	if !call(b, 0x6f, cfg) || !call(a, 0x70, create) || !call(a, 22, packet{}.ints(1, 20, 30, 1)) {
		t.Fatal("create")
	}
	if len(a.inbox) != 3 || (<-a.inbox)[0] != 0x97 || le.Uint16((<-a.inbox)[1:]) != 14 || le.Uint32((<-a.inbox)[7:]) != 1 {
		t.Fatal("room packets")
	}
	a.publishPeer()
	info := a.info()
	look := a.actor.view.Load().info(a.actor.id)
	if info[len(info)-78] != 1 || look[len(look)-65] != 1 {
		t.Fatal("missing party match indicators", info[len(info)-78], look[len(look)-65])
	}
	r := a.actor.room
	id := packet{}.ints(r.id)
	if call(b, 2, id.ints(0)) || call(b, 0x70, id.ints(9, 1, 80, 0).text("Hijack")) {
		t.Fatal("owner")
	}
	b.actor.here.Store(&presence{level: 31})
	if call(b, 0x71, id.ints(0, 0, 0)) {
		t.Fatal("level")
	}
	b.actor.here.Store(&presence{level: 30})
	if !call(a, 20, packet{}.text("Two")) || !call(b, 21, packet{}.ints(1)) || b.actor.waiting || b.actor.room != r || !g.groupChat(b.actor, 14, packet{1}) {
		t.Fatal("accept")
	}
	if !call(a, 1, packet{}.ints(2)) || !b.actor.waiting || !call(b, 0x71, id.ints(0, 0, 0)) {
		t.Fatal("rejoin")
	}
	if !g.partyRequest(a.actor, packet{0x29}.text("Two").ints(0), now) || !g.partyRequest(b.actor, packet{0x2a}.ints(1), now) || len(r.members) != 2 {
		t.Fatal("party from room")
	}
	if !g.partyRequest(a.actor, packet{0xd0}.short(4).text("Two"), now) || r.members[0] != b.actor {
		t.Fatal("room leader")
	}
	a.leave()
	if len(r.members) != 1 || r.members[0] != b.actor || !call(b, 2, id.ints(0)) || len(g.rooms) != 0 {
		t.Fatal("cleanup")
	}
}
func TestRaidChannelClaim(t *testing.T) {
	now := time.Unix(10000, 0)
	var claim raidClaim
	v := &channelView{channel: &commandChannel{}, ids: map[int32]bool{}}
	v.channel.commander.Store(123)
	for i := int32(1); i <= 44; i++ {
		v.ids[i] = true
	}
	claim.hit(now, v)
	if claim.owner(now) != 0 {
		t.Fatal("44 players")
	}
	v.ids[45] = true
	claim.hit(now, v)
	other := &channelView{channel: &commandChannel{}, ids: v.ids}
	other.channel.commander.Store(234)
	claim.hit(now.Add(500*time.Second), other)
	if claim.owner(now.Add(909*time.Second)) != 123 {
		t.Fatal("timer")
	}
	claim.hit(now.Add(910*time.Second), other)
	if claim.owner(now.Add(910*time.Second)) != 234 {
		t.Fatal("new claim")
	}
}

func TestChannelBonusCap(t *testing.T) {
	n := &npc{data: &npcData{Level: 20}}
	n.data.Reward.XP = 1000
	pool := partyRoster{channelPool: true}
	for i := range 10 {
		a := &participant{id: int32(i + 1)}
		a.here.Store(&presence{level: 20})
		a.publishView(&peerView{level: 20})
		pool.members = append(pool.members, a)
	}
	n.damage = map[*participant]int64{pool.members[0]: 50}
	v := n.partyShares(&pool, 50, nil, 0, rewardRates{xp: 1, sp: 1})
	if len(v) != 10 || v[0].xp != 220 {
		t.Fatal(v)
	}
}
