package interlude

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"l2solo/internal/storage"
)

const (
	clanTreasuryFlag   = "L2SOLO_BARTZ_CLAN_TREASURY"
	clanGearFlag       = "L2SOLO_BARTZ_CLAN_GEAR"
	clanExpeditionFlag = "L2SOLO_BARTZ_CLAN_EXPEDITION"
)

type bartzClanClock struct {
	next     time.Time
	turn     int
	deferred uint8
}

type bartzClanPlans struct {
	officers                   officerBook
	reviews                    map[int32]bartzClanReview
	schedule                   bartzSupplySchedule
	treasury, gear, expedition bartzClanClock
	run                        *bartzClanRun
	supply                     bartzClanClock
	restock                    bartzClanClock
	recovery                   bartzClanClock
	issued                     map[int32]bartzClanIssue
}

func (w *worldTrio) tryBartzClanPlans(now time.Time) (*huntingParty, error) {
	if w.officerEnabled() {
		w.recommendOfficer(now)
	}
	return w.runBartzClanPlans(now, time.Now)
}

func (w *worldTrio) runBartzClanPlans(now time.Time, clock func() time.Time) (*huntingParty, error) {
	if w.bartzClanWorkEnabled(supplyScheduleFlag) {
		s := &w.clanPlans.schedule
		*s = bartzSupplySchedule{clock: clock}
		defer func() { s.clock = nil }()
	}
	if p, err := w.tryBartzClanTreasury(now); p != nil || err != nil {
		return p, err
	}
	if p, err := w.tryBartzClanGear(now); p != nil || err != nil {
		return p, err
	}
	if p, err := w.tryBartzClanSupply(now); p != nil || err != nil {
		return p, err
	}
	if p, err := w.tryBartzClanRestock(now); p != nil || err != nil {
		return p, err
	}
	if p, err := w.clanPlan(now, clanRecoveryFlag, &w.clanPlans.recovery, w.recoverClanMember); p != nil || err != nil {
		return p, err
	}
	_, err := w.tryBartzClanExpedition(now)
	return nil, err // the normal hunting pulse follows the chosen focus
}

func (w *worldTrio) clanPlan(now time.Time, flag string, c *bartzClanClock, act func(*huntingParty, *play, time.Time) (bool, error)) (*huntingParty, error) {
	if now.Before(c.next) || !w.bartzClanWorkEnabled(flag) || w.g.db == nil || w.g.q == nil {
		return nil, nil
	}
	plans := &w.clanPlans
	if s := &plans.schedule; s.clock != nil && c != &plans.expedition {
		// Both ledger and legacy supply discover returns inside the operation.
		// Always run that check, then charge its time before optional restock.
		if c != &plans.supply && !s.begin(c) {
			return nil, nil
		}
		defer s.finish(s.clock())
	}
	c.next = now.Add(5 * time.Second)
	for range w.parties {
		i := c.turn % len(w.parties)
		c.turn = (i + 1) % len(w.parties)
		p := w.parties[i]
		l := w.bartzClanParty(p, now, false)
		if l == nil || !p.clanTeam(l) {
			continue
		}
		// At most one eligible group per scan, rotating even after a refusal.
		ok, err := act(p, l, now)
		if goodsRejected(err) || errors.Is(err, errWarehouseFull) || errors.Is(err, errWarehouseClan) || errors.Is(err, errWarehouseLeader) {
			return nil, nil
		}
		if err != nil || !ok {
			return nil, err
		}
		c.next = now.Add(time.Minute)
		return p, nil
	}
	return nil, nil
}

func (p *huntingParty) clanTeam(l *play) bool {
	if len(p.members) != 3 || l == nil || l.actor == nil || !slices.Contains(p.members, l) || !l.actor.clan.leader || l.actor.bartzClanID() != l.actor.id {
		return false
	}
	for _, s := range p.members {
		if s == nil || s.actor == nil || !s.worldBot || s.qaPilot || s.localMapBot || !s.bartzClanAccount() || s.actor.bartzClanID() != l.actor.id || s.actor.clan.name != l.actor.clan.name || s.actor.clan.leader != (s == l) {
			return false
		}
	}
	return true
}

// Lock the same row as Enlist. Only a three-bot clan with an exact
// character/owner match can authorize a plan. Offline extras also veto it.
func (p *huntingParty) verifyBartzClan(ctx context.Context, q *storage.Queries, l *play) error {
	if !p.clanTeam(l) {
		return errRefused
	}
	c, err := q.LockClan(ctx, l.actor.id)
	if err != nil {
		return err
	}
	if c.Leader != l.actor.id || c.Name != l.actor.clan.name || c.Rank != l.actor.clan.rank {
		return errRefused
	}
	rows, err := q.ClanRoster(ctx, c.Leader)
	if err != nil {
		return err
	}
	if !p.matchesClanRoster(l, rows) {
		return errRefused
	}
	for _, s := range p.members {
		chars, err := q.InterludeCharacters(ctx, s.user)
		if err != nil {
			return err
		}
		if len(chars) != 1 || chars[0].OwnerName != s.user || chars[0].ObjectID != s.actor.id || chars[0].ClassID != s.selected.ClassID {
			return errRefused
		}
	}
	return nil
}

func (p *huntingParty) matchesClanRoster(l *play, rows []storage.ClanRosterRow) bool {
	if len(rows) != 3 || len(p.members) != 3 {
		return false
	}
	for _, s := range p.members {
		if !slices.ContainsFunc(rows, func(row storage.ClanRosterRow) bool {
			return row.ObjectID == s.actor.id && row.ClassID == s.selected.ClassID && row.Name == s.selected.Name && row.Leader == l.actor.id && row.ClanName == l.actor.clan.name && row.Rank == l.actor.clan.rank
		}) {
			return false
		}
	}
	return true
}

func (w *worldTrio) tryBartzClanGear(now time.Time) (*huntingParty, error) {
	return w.clanPlan(now, clanGearFlag, &w.clanPlans.gear, w.giveClanGear)
}

// GearItem.spare plus CT0's regular class, load and stat comparisons.
func (w *worldTrio) clanGift(p *huntingParty, l *play, now time.Time) (*play, held) {
	var best *play
	var item held
	var gain int64
	for _, v := range w.peerLots(l, now) {
		for _, s := range p.members {
			if !peerNear(l, s) || slices.ContainsFunc(s.bag(), func(h held) bool { return h.ItemID == v.ItemID }) || s.gearUpgrade() != 0 || now.Before(w.peerTrade.bought[[2]int32{s.actor.id, v.ItemID}]) ||
				!bartzSuitable(classFamily(s.selected.ClassID), v.def) || !wearableGrade(v.def.grade, s.base().level) {
				continue
			}
			slots, weight := s.kitRoom()
			if slots <= 1 || weight <= int64(v.def.weight) {
				continue
			}
			if value := s.candidateScore()(v.ItemID); value > gain {
				gain, best, item = value, s, v
			}
		}
	}
	return best, item
}

func (w *worldTrio) giveClanGear(p *huntingParty, l *play, now time.Time) (bool, error) {
	b, v := w.clanGift(p, l, now)
	if b == nil {
		return false, nil
	}
	a, z := l.goodsSnapshot(), b.goodsSnapshot()
	roster := l.actor.roster()
	ctx, cancel := context.WithTimeout(l.ctx, 3*time.Second)
	defer cancel()
	err := l.commitExchange(ctx, func(ctx context.Context, q *storage.Queries, _ *sql.Tx) error {
		if err := exchangeGoods(ctx, q, a, z, []goodsLine{{object: v.ObjectID, item: v.ItemID, qty: 1}}, nil, l.base().maxLoad, b.base().maxLoad); err != nil {
			return err
		}
		if w.bartzClanParty(p, now, false) != l || !peerNear(l, b) {
			return errRefused
		}
		return p.verifyBartzClan(ctx, q, l)
	})
	if err != nil {
		return false, err
	}
	if b.bags == nil {
		b.bags = make(map[int32]bag)
	}
	l.bags[l.actor.id], b.bags[b.actor.id] = a.bag(), z.bag()
	if w.peerTrade.bought == nil {
		w.peerTrade.bought = make(map[[2]int32]time.Time)
	}
	w.peerTrade.bought[[2]int32{b.actor.id, v.ItemID}] = now.Add(30 * time.Minute)
	l.publishPeer()
	b.publishPeer()
	// clanGift excludes a pre-existing copy. creditGoods generated a
	// new object in the recipient's snapshot, never reuse the donor ID.
	if w.bartzClanWorkEnabled(clanKitFlag) {
		if gift := z.findItem(v.ItemID); gift != nil && gift.ObjectID != v.ObjectID {
			guard := bartzClanPledge{leader: l, donor: b, roster: roster, now: now}
			return true, w.fitClanGift(p, guard, gift.InterludeItem)
		}
	}
	return true, nil
}
