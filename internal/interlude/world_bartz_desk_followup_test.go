package interlude

import (
	"testing"
	"time"
)

func followFixture(t *testing.T) (*huntingParty, *npc, time.Time) {
	t.Helper()
	t.Setenv(deskFollowFlag, "1")
	_, p, _, now := journeyFixture(t, 0)
	if busy, err := p.deskGather(now); busy || err != nil {
		t.Fatal("gather", err)
	}
	j := p.formation.journey
	n := &npc{id: 819001, point: j.anchor, hp: 120, maxHP: 120, data: &npcData{ID: 20001, Type: "Monster", Level: 40}}
	n.data.Reward.XP = 150
	p.focus = n
	p.startDeskFight(now)
	if p.formation.follow == nil {
		t.Fatal("no record of Journey pull")
	}
	p.formation.journey = nil
	return p, n, now
}

func followWin(t *testing.T) (*huntingParty, *npc, time.Time) {
	t.Helper()
	p, n, now := followFixture(t)
	n.hp = 0
	n.damage = map[*participant]int64{p.members[1].actor: 120}
	p.members[2].selected.Xp++
	p.finishDeskFight(now)
	if f := p.formation.follow; f == nil || f.won != now {
		t.Fatal("no verified win")
	}
	p.focus = nil
	return p, n, now
}

func TestBartzFollowOutcome(t *testing.T) {
	for _, why := range []string{"lost", "living", "foreign", "despawn", "noXP", "uncommitted", "replaced", "disabled"} {
		t.Run(why, func(t *testing.T) {
			p, n, now := followFixture(t)
			n.hp = 0
			n.damage = map[*participant]int64{p.members[1].actor: 120}
			p.members[0].selected.Xp++
			switch why {
			case "lost":
				p.focus = nil
			case "living":
				n.hp = 1
			case "foreign":
				n.damage = map[*participant]int64{{}: 120}
			case "despawn":
				n.destroyed.Store(true)
			case "noXP":
				p.members[0].selected.Xp--
			case "uncommitted":
				n.killUncertain = true
			case "replaced":
				p.focus = &npc{}
			case "disabled":
				t.Setenv(deskFollowFlag, "")
			}
			p.finishDeskFight(now)
			if p.formation.follow != nil {
				t.Fatal("counted an unconfirmed outcome")
			}
		})
	}
}

func TestBartzFollowRecovery(t *testing.T) {
	p, _, now := followWin(t)
	s := p.members[2]
	s.selected.ClassID = 15
	s.health = 65
	s.mp = 14
	s.regen = now.Add(regenPeriod)
	if !p.waitDeskFollow(now, false) || !p.waitDeskFollow(s.regen, false) {
		t.Fatal("did not wait on both limits")
	}
	s.health = 66
	if !p.waitDeskFollow(s.regen, false) {
		t.Fatal("ignored low healer MP")
	}
	s.health = 65
	s.mp = 15
	if !p.waitDeskFollow(s.regen, false) {
		t.Fatal("ignored low HP")
	}
	s.mp = 14
	now = s.regen
	if err := s.updateLife(now); err != nil {
		t.Fatal(err)
	}
	if p.waitDeskFollow(now, false) || p.formation.follow == nil || s.health < 66 || s.mp < 15 {
		t.Fatal("ordinary regen did not release wait", s.health, s.mp)
	}
}

func TestBartzFollowNext(t *testing.T) {
	p, old, now := followWin(t)
	f := p.formation.follow
	r := p.members[0].actor.roster()
	p.finishDeskFight(now.Add(time.Second))
	if !p.waitDeskFollow(now.Add(regenPeriod-time.Nanosecond), false) || f.won != now || r != p.members[0].actor.roster() {
		t.Fatal("unstable pause")
	}
	now = now.Add(regenPeriod)
	if p.waitDeskFollow(now, false) {
		t.Fatal("unexpected waiting")
	}
	n := &npc{id: 819002, point: old.point, hp: 100, data: old.data}
	for _, s := range p.members {
		s.visible = map[int32]*npc{n.id: n, old.id: old}
	}
	if !f.next(p, n, now) || f.next(p, old, now) {
		t.Fatal("bad fresh target")
	}
	old.hp = 100
	old.damage = nil
	if f.next(p, old, now) {
		t.Fatal("repeated first spawn")
	}
	n.damage = map[*participant]int64{{}: 1}
	if f.next(p, n, now) {
		t.Fatal("existing damage ignored")
	}
	n.damage = nil
	n.x += 551
	if f.next(p, n, now) {
		t.Fatal("too distant")
	}
	n.x -= 551
	n.data.Level = 36
	if f.next(p, n, now) {
		t.Fatal("wrong level")
	}
	n.data.Level = 40
	delete(p.members[2].visible, n.id)
	if f.next(p, n, now) {
		t.Fatal("not visible to all")
	}
}

func TestBartzFollowCancel(t *testing.T) {
	for _, why := range []string{"channel", "order", "transfer", "guard", "time", "reverse", "death", "invitation", "override", "split", "danger"} {
		t.Run(why, func(t *testing.T) {
			p, _, now := followWin(t)
			lead, other := p.members[0], p.members[1]
			switch why {
			case "channel":
				lead.actor.roster().channelPool = true
			case "order":
				lead.actor.roster().campOrder.Store(&bartzCampOrder{stay: true})
			case "transfer":
				if !lead.game.partyRequest(lead.actor, packet{0xd0}.short(4).text(other.actor.name), now) {
					t.Fatal("leader change rejected")
				}
			case "guard":
				lead.selected.ClassID = 11
			case "time":
				now = now.Add(6 * regenPeriod)
			case "reverse":
				now = now.Add(-time.Second)
			case "death":
				other.health = 0
			case "invitation":
				other.actor.pendingInvite.Store(true)
			case "override":
				p.waitDeskFollow(now, true)
			case "split":
				other.selected.PosX += 480
				p.waitDeskFollow(now, false)
			case "danger":
				n := &npc{id: 415, hp: 1, data: &npcData{ID: 20001, Type: "Monster"}}
				n.hate = map[*participant]int64{lead.actor: 20}
				lead.visible = map[int32]*npc{n.id: n}
			}
			if p.formation.follow != nil {
				p.finishDeskFight(now)
			}
			if p.formation.follow != nil {
				t.Fatal("stale follow-up survived", why)
			}
		})
	}
}

func testBartzFollowStorage(t *testing.T, g *Game) {
	t.Helper()
	t.Setenv(deskFollowFlag, "1")
	testBartzJourneyStorage(t, g)
}

func checkFollowHunt(t *testing.T, w *worldTrio, now time.Time, first, second *npc, initial int64) {
	t.Helper()
	p := w.parties[0]
	a, b, c := w.members[0], w.members[1], w.members[2]
	group := a.actor.roster()
	f := p.formation.follow
	if f == nil || f.target != first || f.won.IsZero() || second.hp != second.maxHP {
		t.Fatal("no recovery after first victory")
	}
	key := bartzPair{a.actor.id, c.actor.id}
	waited, engaged := false, false
	var earned int64
	for range 320 {
		now = now.Add(100 * time.Millisecond)
		if err := w.partyTick(now); err != nil {
			t.Fatal(err)
		}
		if first.hp != 0 || p.focus == first || a.actor.roster() != group || b.actor.roster() != group || c.actor.roster() != group {
			t.Fatal("old pull repeated or roster lost")
		}
		if now.Before(f.won.Add(regenPeriod)) {
			if p.focus != nil || second.hp != second.maxHP || w.memory[key].n != 1 {
				t.Fatal("early second pull")
			}
			waited = true
		}
		engaged = engaged || p.focus == second
		if second.hp > 0 || w.memory[key].n < 2 {
			continue
		}
		if !engaged || !waited || w.memory[key].n != 2 || p.formation.follow != nil {
			t.Fatal("unexpected follow-up outcome")
		}
		var total int64
		if err := w.g.db.QueryRowContext(t.Context(), "SELECT sum(xp) FROM interlude_characters WHERE object_id IN ($1,$2,$3)", a.actor.id, b.actor.id, c.actor.id).Scan(&total); err != nil || total <= initial {
			t.Fatal("no second committed award", total, err)
		}
		if earned != 0 {
			if total != earned {
				t.Fatal("duplicate XP")
			}
			return
		}
		earned = total
	}
	t.Fatal("no second kill", waited, engaged, second.hp, w.memory[key])
}
