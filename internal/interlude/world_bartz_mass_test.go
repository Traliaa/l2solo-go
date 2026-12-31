package interlude

import (
	"fmt"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func massHunters(t *testing.T, count int, guards bool) (*worldTrio, *raidParty) {
	t.Helper()
	p, tank, _, leader, r := raidHunters(t, guards)
	t.Setenv("L2SOLO_BARTZ_RAID", "")
	t.Setenv("L2SOLO_BARTZ_MASS", "1")
	leader.bags = map[int32]bag{leader.actor.id: {{InterludeItem: storage.InterludeItem{ItemID: 8871, Quantity: 1, EquippedSlot: -1}}}}
	w := &worldTrio{g: tank.game, parties: []*huntingParty{p}, members: p.members}
	for i := 1; i < count; i++ {
		q := &huntingParty{home: p.home, origin: p.home}
		group := &partyRoster{cursor: &lootCursor{}}
		for j, class := range []int32{4, 15, 11} {
			id := int32(3*i + j + 1)
			s := &play{inside: true, worldBot: true, ctx: t.Context(), game: w.g, selected: &character{ObjectID: id, Name: fmt.Sprintf("Hunter%d", id), ClassID: class, PosX: spawnX, PosY: spawnY, PosZ: spawnZ, Xp: 20}, stream: &stream{Conn: &packetSink{}}}
			s.enter()
			t.Cleanup(s.leave)
			if class == 15 {
				s.learned = []skillDefinition{aidRank(1011)}
			}
			group.members = append(group.members, s.actor)
			q.members = append(q.members, s)
		}
		for _, s := range q.members {
			s.actor.party.Store(group)
			s.publishPeer()
			if err := s.syncNPCs(); err != nil {
				t.Fatal(err)
			}
		}
		w.parties = append(w.parties, q)
		w.members = append(w.members, q.members...)
	}
	t.Cleanup(func() {
		for _, q := range w.parties {
			if q.raid.mass != nil {
				_ = q.raid.mass.close(time.Now())
			}
		}
	})
	return w, r
}

func massStep(t *testing.T, w *worldTrio, now time.Time) {
	t.Helper()
	w.beginHunts()
	if err := w.bartzMass(now); err != nil {
		t.Fatal(err)
	}
	for i := range w.parties {
		if err := w.hunt(w.parties[w.huntIndex(i)], now); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBartzMassPulse(t *testing.T) {
	w, r := massHunters(t, 2, true)
	p, q := w.parties[0], w.parties[1]
	now := time.Now()
	massStep(t, w, now)
	m := p.raid.mass
	if m == nil || q.raid.mass != m || m.commander != p.members[0] || m.tank != p.members[2] ||
		p.focus != r.boss || q.focus != r.boss || m.tank.auto != r.guards[0] || w.claims[r.boss] == nil {
		t.Fatal("expected one channel and initial guard pull")
	}
	for _, s := range w.members {
		if s.actor.looters.Load() != m.view || s != m.tank && (s.auto != nil || len(s.pending) > 0) {
			t.Fatal("attacked before tank", s.actor.id)
		}
	}
	if err := m.tank.land(r.guards[0], now, 10); err != nil {
		t.Fatal(err)
	}
	q.raid.tank.health = 49
	q.raid.tank.publishPeer()
	massStep(t, w, now)
	if q.raid.tank.auto != r.guards[0] || q.raid.damage.auto != r.guards[0] || p.raid.damage.auto != r.guards[0] ||
		len(q.raid.medic.pending) != 1 || q.raid.medic.target != q.raid.tank.actor.id {
		t.Fatal("missing common target or local healer")
	}
	r.guards[0].health(now, r.guards[0].hp)
	massStep(t, w, now)
	if p.raid.target != r.boss || q.raid.target != r.boss || q.raid.damage.auto == r.boss {
		t.Fatal("guard assist hate must not count as a tank strike on boss")
	}
	r.boss.health(now, r.boss.hp)
	if err := w.bartzMass(now); err != nil {
		t.Fatal(err)
	}
	for _, s := range w.members {
		if s.actor.looters.Load() != nil || s.actor.cc != nil || s.actor.roster() == nil {
			t.Fatal("incorrect channel cleanup", s.actor.id)
		}
	}
	if p.focus != nil || q.focus != nil || m.commander.count(8871) != 1 || !now.Before(q.raid.retry) {
		t.Fatal("release or guide")
	}
}

func TestBartzMassEligibility(t *testing.T) {
	for _, mode := range []string{"off", "world", "qa", "guide", "wrong leader", "guest", "weak", "range", "span", "healer", "other fight", "claimed", "trade", "invitation", "no channel"} {
		t.Run(mode, func(t *testing.T) {
			w, r := massHunters(t, 2, false)
			p, q := w.parties[0], w.parties[1]
			now := time.Now()
			w.beginHunts()
			switch mode {
			case "off":
				t.Setenv("L2SOLO_BARTZ_MASS", "")
			case "world":
				w.g.server.ID = 2
			case "qa":
				w.qa = true
			case "guide":
				p.members[0].bags = nil
			case "wrong leader":
				p.members[2].bags = map[int32]bag{p.members[2].actor.id: p.members[0].bag()}
				p.members[0].bags = nil
			case "guest":
				q.members[2].actor.mapBot = false
			case "weak":
				q.members[2].health = 80
			case "range":
				q.members[0].selected.PosX += 800
			case "span":
				for _, s := range q.members {
					s.selected.Xp = 28
				}
			case "healer":
				q.members[1].learned = nil
			case "other fight":
				r.boss.damage = map[*participant]int64{{id: 99}: 50}
			case "claimed":
				w.claims[r.boss] = &huntingParty{}
			case "trade":
				w.peerTrade.pending = &peerTransfer{buyer: q.members[2]}
			case "invitation":
				q.members[2].actor.pendingInvite.Store(true)
			case "no channel":
				delete(w.g.chat, q.members[0].actor)
			}
			if err := w.bartzMass(now); err != nil || p.raid.mass != nil || q.raid.mass != nil || p.members[0].actor.cc != nil {
				t.Fatal("invalid mass admission", err)
			}
		})
	}
}

func TestBartzMassRelease(t *testing.T) {
	for _, mode := range []string{"death", "changed", "foreign", "disabled", "trade", "expired", "stall", "removed"} {
		t.Run(mode, func(t *testing.T) {
			w, r := massHunters(t, 2, false)
			p, q := w.parties[0], w.parties[1]
			now := time.Now()
			massStep(t, w, now)
			if p.raid.mass == nil {
				t.Fatal("not assembled")
			}
			switch mode {
			case "death":
				q.members[2].health = 0
			case "changed":
				q.members[1].actor.party.Store(nil)
			case "foreign":
				r.boss.hate = map[*participant]int64{{id: 91}: 1}
			case "disabled":
				t.Setenv("L2SOLO_BARTZ_MASS", "")
			case "trade":
				w.peerTrade.pending = &peerTransfer{seller: q.members[0]}
			case "stall":
				q.members[2].store = &privateStore{requests: make(chan goodsRequest)}
				defer func() { q.members[2].store = nil }()
			case "removed":
				w.parties = w.parties[:1]
			case "expired":
				now = now.Add(5 * time.Minute)
			}
			if err := w.bartzMass(now); err != nil || p.raid.mass != nil || q.raid.mass != nil || p.members[2].auto != nil || !now.Before(p.raid.retry) {
				t.Fatal("did not release", err)
			}
			for _, s := range w.members {
				if s.actor.looters.Load() != nil || s.actor.cc != nil {
					t.Fatal("channel still active")
				}
			}
		})
	}
}

func TestBartzMassRally(t *testing.T) {
	w, r := massHunters(t, 2, false)
	p, q := w.parties[0], w.parties[1]
	for _, s := range q.members {
		s.selected.PosX += 550
		s.publishPeer()
	}
	now := time.Now()
	massStep(t, w, now)
	if p.raid.mass == nil || p.raid.tank.auto != nil || len(q.raid.tank.move.path) == 0 || q.raid.tank.selected.PosX != spawnX+550 {
		t.Fatal("expected approach without teleport or premature pull")
	}
	massStep(t, w, now.Add(8*time.Second))
	massStep(t, w, now.Add(8*time.Second))
	if p.raid.mass == nil || p.raid.mass.gathering || p.raid.tank.auto != r.boss || q.raid.tank.auto != nil {
		t.Fatal("missing tank pull after gathering")
	}
}

func TestBartzMassRetry(t *testing.T) {
	w, _ := massHunters(t, 2, false)
	p := w.parties[0]
	now := time.Now()
	w.beginHunts()
	if err := w.bartzMass(now); err != nil || p.raid.mass == nil {
		t.Fatal("no channel", err)
	}
	first := p.raid.mass
	if err := first.close(now); err != nil {
		t.Fatal(err)
	}
	w.beginHunts()
	if err := w.bartzMass(now.Add(59 * time.Second)); err != nil || p.raid.mass != nil {
		t.Fatal("premature retry", err)
	}
	if err := w.bartzMass(now.Add(time.Minute)); err != nil || p.raid.mass == nil || p.raid.mass.view == first.view {
		t.Fatal("failed to reassemble", err)
	}
}

func TestBartzMassRights(t *testing.T) {
	for _, count := range []int{2, 14, 15} {
		w, r := massHunters(t, count, false)
		now := time.Now()
		w.beginHunts()
		if err := w.bartzMass(now); err != nil {
			t.Fatal(err)
		}
		m := w.parties[0].raid.mass
		if m == nil || len(m.view.ids) != count*3 {
			t.Fatal("channel size", count)
		}
		if err := m.tank.land(r.boss, now, 100); err != nil {
			t.Fatal(err)
		}
		want := int32(0)
		if count == 15 {
			want = m.commander.actor.id
		}
		if got := r.boss.rights.owner(now); got != want || !w.parties[1].raidIntact(now) {
			t.Fatal("CT0 privilege", count, got, want)
		}
	}
}

func TestBartzMassGuideAfterSelection(t *testing.T) {
	w, _ := massHunters(t, 2, false)
	now := time.Now()
	w.beginHunts()
	var seats []bartzSeat
	for _, p := range w.parties {
		seat, ok := w.massSeat(p, now)
		if !ok {
			t.Fatal("party not ready")
		}
		seats = append(seats, seat)
	}
	seats = massSeats(seats)
	if len(seats) != 2 {
		t.Fatal("missing parties")
	}
	lead, guest := seats[0].leader, seats[1].leader
	guest.bags = map[int32]bag{guest.actor.id: lead.bag()}
	lead.bags = nil
	if openMassChannel(seats, now, nil) != nil || lead.actor.invite != nil || guest.actor.invite != nil || lead.actor.cc != nil || guest.actor.cc != nil {
		t.Fatal("guest guide authorized the commander")
	}
}
