package interlude

import (
	"bytes"
	"math"
	"testing"
	"time"
)

// Apply the native damage and monster AI paths. The session is between
// attacks and has no outstanding physical or magical impact.
func routineCombat(t *testing.T, b *play, at time.Time) *npc {
	t.Helper()
	n := &npc{id: 800011, point: position(b.selected), data: &npcData{Type: "Monster", ID: 20101, Level: 3}, hp: 300, maxHP: 300}
	n.data.Reward.XP = 20
	n.x += 40
	b.visible = map[int32]*npc{n.id: n}
	b.auto, b.target = n, n.id
	if err := b.land(n, at, 1); err != nil {
		t.Fatal(err)
	}
	n.mu.Lock()
	target := n.thinkAttackTarget()
	n.mu.Unlock()
	if target != b.actor || n.hp != 299 {
		t.Fatal("missing combat")
	}
	return n
}

func TestBartzClanRoutineLimits(t *testing.T) {
	t.Setenv(clanRoutineFlag, "1")
	b, q := interestFixture(t)
	n := routineCombat(t, b, q.at)
	n.x = b.selected.PosX + 900
	b.health = b.base().hp * .8
	g := b.game
	g.mu.Lock()
	defer g.mu.Unlock()
	valid := func() bool { return b.clanInterestValidLocked(q, q.player.clan) }
	if !valid() {
		t.Fatal("80 percent at 900")
	}
	b.health = math.Nextafter(b.health, 0)
	if valid() {
		t.Fatal("below 80 percent")
	}
	b.health = b.base().hp
	n.z++
	if valid() {
		t.Fatal("3D distance")
	}
	n.z--
	n.mu.Lock()
	ok := valid()
	n.mu.Unlock()
	if ok {
		t.Fatal("contested lock")
	}
	n.victim = b.actor
	if !valid() || n.victim != b.actor || n.attackTarget != b.actor.id || b.auto != n || b.target != n.id {
		t.Fatal("combat changed")
	}
}

func TestBartzClanRoutineRefusals(t *testing.T) {
	t.Setenv(clanRoutineFlag, "1")
	for _, why := range []string{"off", "world", "leader", "clan", "group", "party channel", "duel", "seat", "pk", "siege", "siege role", "raid", "tower", "guard", "dead", "wrong victim", "wrong aim", "no hate", "foreign damage", "foreign hate", "unseen", "lost target", "second attacker", "second hit", "second spell", "expired", "path", "cast", "stun", "trade", "shop", "invite", "promise", "cooldown", "qa"} {
		t.Run(why, func(t *testing.T) {
			b, q := interestFixture(t)
			n := routineCombat(t, b, q.at)
			g := b.game
			g.mu.Lock()
			defer g.mu.Unlock()
			if !b.clanInterestValidLocked(q, q.player.clan) {
				t.Fatal("routine unavailable")
			}
			switch why {
			case "off":
				t.Setenv(clanRoutineFlag, "")
			case "world":
				g.server.ID = 2
			case "leader":
				q.player.clan.leader = false
			case "clan":
				b.actor.clan = q.player.clan
			case "group":
				b.actor.party.Store(&partyRoster{members: []*participant{b.actor, q.player}})
			case "party channel":
				q.group = &partyRoster{}
			case "duel":
				b.actor.match.Store(&matchSeat{})
			case "seat":
				b.seat = &matchSeat{}
			case "pk":
				b.selected.PkKills = 1
			case "siege":
				b.battlefield = &NobleField{castle: CastleField{Inside: func(int32, int32, int32) bool { return true }}}
			case "siege role":
				b.actor.field.Store(&NobleField{})
			case "raid":
				n.raid = &raidParty{}
			case "tower":
				n.castleTower = true
			case "guard":
				n.castleGuard = true
			case "dead":
				n.hp = 0
			case "wrong victim":
				n.victim = q.player
			case "wrong aim":
				n.attackTarget = q.player.id
			case "no hate":
				n.hate = nil
			case "foreign damage":
				n.damage[q.player] = 1
			case "foreign hate":
				n.hate[q.player] = 1
			case "unseen":
				b.visible = nil
			case "lost target":
				b.target = 0
			case "second attacker", "second hit", "second spell":
				other := &npc{id: n.id + 1, data: n.data, hp: 1}
				b.visible[other.id] = other
				if why == "second hit" {
					other.victim = b.actor
				} else if why == "second spell" {
					other.magic = &monsterMagic{target: b.actor}
				} else {
					other.attackTarget = b.actor.id
				}
			case "expired":
				q.at = q.at.Add(15 * time.Second)
			case "path":
				b.move.path = []point{{}}
			case "cast":
				b.pending = []impact{{spell: &attackSkill{}}}
			case "stun":
				b.boosts = map[int32]herbEffect{1: {group: "STUN", until: q.at.Add(time.Second)}}
			case "trade":
				b.actor.deal = &tradeEnd{}
			case "shop":
				b.store = &privateStore{mode: 1}
			case "invite":
				b.actor.clanInvite = clanInvitation{until: q.at.Add(time.Second)}
			case "promise":
				rival := &participant{id: 88, clan: clanRecord{id: 88, leader: true}}
				rival.here.Store(&presence{})
				g.chat[rival] = make(chan packet, 1)
				g.promiseGuildHelpLocked(b.actor, rival, q.at)
			case "cooldown":
				b.bartzReplyAfter = q.at.Add(time.Second)
			case "qa":
				b.qaPilot = true
			}
			if b.clanInterestValidLocked(q, q.player.clan) {
				t.Fatal("unsafe answer")
			}
		})
	}
}

func testBartzRoutineStorage(t *testing.T, g *Game) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_CHAT", "1")
	t.Setenv(clanInterestFlag, "1")
	t.Setenv(clanRoutineFlag, "1")
	t.Setenv(bartzPromiseFlag, "1")
	makePlayer := guildStoragePlayers(t, g)
	h := makePlayer("routine_owner", "Founder", false, "Hunters")
	defer h.leave()
	x := makePlayer("routine_rival", "Rival", false, "Rivals")
	defer x.leave()
	b := makePlayer("w1_starter_4", "Volunteer", true, "")
	defer b.leave()
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(h.process(ctx, packet{0x38}.text("набор на марку").ints(4)))
	must(h.socialTick())
	promise := g.guildPromises[b.actor.id]
	if promise.requester != h.actor {
		t.Fatal("missing promise")
	}
	n := routineCombat(t, b, time.Now())
	b.health = b.base().hp * .8
	b.publishPeer()
	ask := func(s *play, want bool) {
		t.Helper()
		before := b.bartzReplyAfter
		sink := s.Conn.(*packetSink)
		start := sink.buf.Len()
		must(s.process(ctx, packet{0x38}.text("Ищешь клан?").ints(2).text(b.actor.name)))
		must(b.socialTick())
		must(s.socialTick())
		out := sink.buf.Bytes()[start:]
		prefix := packet{0x4a}.ints(b.actor.id, 2).text(b.actor.name)
		expected := 0
		if want {
			expected = 1
		}
		if bytes.Count(out, prefix) != expected || want && !bytes.Contains(out, prefix.text(clanRoutineReply)) || want == before.Equal(b.bartzReplyAfter) {
			t.Fatal("routine response", s.user, want)
		}
		if b.target != n.id || b.auto != n || n.attackTarget != b.actor.id || n.hp != 299 || b.actor.clanInvite.clan || b.actor.clan.id != 0 || g.guildPromises[b.actor.id] != promise || b.count(1419) != 1 {
			t.Fatal("side effects")
		}
	}
	ask(x, false)
	t.Setenv(clanRoutineFlag, "")
	ask(h, false)
	t.Setenv(clanRoutineFlag, "1")
	ask(h, true)
	ask(h, false)
	var ok bool
	must(g.db.QueryRowContext(ctx, `SELECT NOT EXISTS(SELECT FROM interlude_members WHERE member=$1)
 AND (SELECT count(*) FROM interlude_members WHERE clan IN ($2,$3))=2`, b.actor.id, h.actor.id, x.actor.id).Scan(&ok))
	if !ok {
		t.Fatal("changed clan membership")
	}
	t.Log("verified busy reply at 80% in solo combat, two founders, promise and unchanged target")
}
