package interlude

import (
	"testing"
	"time"
)

func raidTravelWorld(t *testing.T, groups int, distance int32) (*worldTrio, *raidParty) {
	t.Helper()
	w, r := massHunters(t, groups, true)
	t.Setenv("L2SOLO_BARTZ_RAID_TRAVEL", "1")
	if groups == 1 {
		t.Setenv("L2SOLO_BARTZ_MASS", "")
		t.Setenv("L2SOLO_BARTZ_RAID", "1")
	}
	dx := spawnX + distance - r.boss.x
	r.boss.x += dx
	r.guards[0].x += dx
	return w, r
}

func TestBartzRaidTravelPulse(t *testing.T) {
	for _, groups := range []int{1, 2} {
		w, r := raidTravelWorld(t, groups, 1300)
		p := w.parties[0]
		now := time.Now()
		if err := w.partyTick(now); err != nil || p.raid.travel == nil {
			t.Fatal("no expedition", groups, err)
		}
		for _, s := range w.members {
			if len(s.move.path) == 0 || s.selected.PosX != spawnX || s.actor.looters.Load() != nil {
				t.Fatal("expected ordinary first step", s.actor.id)
			}
		}
		for i := 1; i <= 200 && p.raid.travel != nil; i++ {
			now = now.Add(100 * time.Millisecond)
			if err := w.partyTick(now); err != nil {
				t.Fatal(err)
			}
			if p.raid.travel != nil {
				for _, s := range w.members {
					if s.actor.looters.Load() != nil || s.auto != nil || s.closingOn != nil || len(s.pending) > 0 {
						t.Fatal("early pull or channel")
					}
				}
			}
		}
		for _, q := range w.parties {
			if q.raid.travel != nil || q.raid.boss != r.boss || q.raid.target != r.guards[0] || (q.raid.mass != nil) != (groups > 1) {
				t.Fatal("handoff", groups, q.raid.travel != nil, q.raid.boss != nil)
			}
			for _, s := range q.members {
				if distance3(position(s.selected), r.boss.location()) > 500 {
					t.Fatal("member left behind")
				}
			}
		}
		if p.raid.tank.closingOn != r.guards[0] && p.raid.tank.auto != r.guards[0] {
			t.Fatal("no tank approach")
		}
	}
}

func TestBartzRaidTravelScout(t *testing.T) {
	for _, width := range []int32{30, 600} {
		w, _ := raidTravelWorld(t, 1, 1300)
		x, y := int32(spawnX+450), int32(spawnY)
		w.g.damageArea = &damageArea{territory: territory{Min: spawnZ - 50, Max: spawnZ + 50, Nodes: []xy{
			{x - 10, y - width}, {x + 10, y - width}, {x + 10, y + width}, {x - 10, y + width},
		}}}
		if err := w.bartzRaidTravel(time.Now()); err != nil {
			t.Fatal(err)
		}
		v := w.parties[0].raid.travel
		if width == 600 {
			if v != nil || len(w.members[0].move.path) != 0 {
				t.Fatal("crossed damage strip")
			}
		} else if v == nil || v.goal.y == y {
			t.Fatal("did not find side approach")
		}
	}
}

func TestBartzRaidTravelAdmission(t *testing.T) {
	for _, mode := range []string{"off", "no raid", "qa", "world", "guest", "weak", "unsupported", "high", "healer", "foreign boss", "foreign guard", "claimed", "far", "local", "floor", "unregistered", "busy", "missing guide"} {
		t.Run(mode, func(t *testing.T) {
			w, r := raidTravelWorld(t, 1, 1300)
			s := w.members[0]
			w.beginHunts()
			switch mode {
			case "off":
				t.Setenv("L2SOLO_BARTZ_RAID_TRAVEL", "")
			case "no raid":
				t.Setenv("L2SOLO_BARTZ_RAID", "")
			case "qa":
				w.qa = true
			case "world":
				w.g.server.ID = 2
			case "guest":
				s.actor.mapBot = false
			case "weak":
				s.health = 89
			case "unsupported":
				r.boss.data.Level = 22
			case "high":
				s.selected.Xp = 29
			case "healer":
				w.members[1].learned = nil
			case "foreign boss":
				other := &participant{id: 77}
				other.here.Store(s.actor.here.Load())
				r.boss.hate = map[*participant]int64{other: 1}
			case "foreign guard":
				r.guards[0].damage = map[*participant]int64{{id: 78}: 10}
			case "claimed":
				w.claims[r.boss] = &huntingParty{}
			case "far":
				r.boss.x = spawnX + 2401
			case "local":
				r.boss.x = spawnX + 700
			case "floor":
				r.boss.z += 300
			case "unregistered":
				w.g.mobiles = r.guards
			case "busy":
				w.peerTrade.pending = &peerTransfer{seller: s}
			case "missing guide":
				w, _ = raidTravelWorld(t, 2, 1300)
				w.members[0].bags = nil
			}
			if err := w.bartzRaidTravel(time.Now()); err != nil || w.parties[0].raid.travel != nil {
				t.Fatal("invalid departure", err)
			}
		})
	}
}

func TestBartzRaidTravelCancellation(t *testing.T) {
	for _, mode := range []string{"timeout", "disabled", "foreign", "death", "attack", "boss gone", "lost member", "trade", "interrupted"} {
		t.Run(mode, func(t *testing.T) {
			w, r := raidTravelWorld(t, 2, 1300)
			now := time.Now()
			if err := w.partyTick(now); err != nil || w.parties[0].raid.travel == nil {
				t.Fatal("start", err)
			}
			s := w.members[4]
			switch mode {
			case "timeout":
				now = now.Add(90 * time.Second)
			case "disabled":
				t.Setenv("L2SOLO_BARTZ_RAID_TRAVEL", "")
			case "foreign":
				r.guards[0].damage = map[*participant]int64{{id: 80}: 1}
			case "death":
				s.health = 0
			case "attack":
				n := &npc{id: 71, data: &npcData{Type: "Monster", Level: 20}, point: position(s.selected), hp: 100, maxHP: 100}
				n.provoke(s.actor)
				s.visible[n.id] = n
			case "boss gone":
				r.boss.health(now, r.boss.hp)
			case "lost member":
				s.actor.party.Store(nil)
			case "trade":
				w.peerTrade.pending = &peerTransfer{buyer: s}
			case "interrupted":
				s.stopMoving()
			}
			if err := w.bartzRaidTravel(now); err != nil {
				t.Fatal(err)
			}
			for _, p := range w.parties {
				if p.raid.travel != nil || !now.Before(p.raid.retry) {
					t.Fatal("did not release group")
				}
				for _, member := range p.members {
					if len(member.move.path) > 0 || member.actor.looters.Load() != nil {
						t.Fatal("left mover behind")
					}
				}
			}
		})
	}
}

func TestBartzRaidTravelWaitAndRetry(t *testing.T) {
	w, _ := raidTravelWorld(t, 1, 1300)
	p := w.parties[0]
	now := time.Now()
	if err := w.partyTick(now); err != nil || p.raid.travel == nil {
		t.Fatal("start", err)
	}
	tank, medic := w.members[2], w.members[1]
	medic.move.start = now.Add(time.Minute)
	now = now.Add(5 * time.Second)
	if err := w.partyTick(now); err != nil {
		t.Fatal(err)
	}
	from := position(tank.selected)
	if err := w.partyTick(now.Add(time.Second)); err != nil || len(tank.move.path) != 0 || position(tank.selected) != from || p.raid.travel == nil {
		t.Fatal("tank did not wait for healer", err)
	}
	if err := p.raid.travel.release(now, false); err != nil {
		t.Fatal(err)
	}
	if err := w.bartzRaidTravel(now.Add(59 * time.Second)); err != nil || p.raid.travel != nil {
		t.Fatal("early retry", err)
	}
	if err := w.bartzRaidTravel(now.Add(time.Minute)); err != nil || p.raid.travel == nil {
		t.Fatal("lost retry", err)
	}
}
