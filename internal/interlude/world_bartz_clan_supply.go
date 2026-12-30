package interlude

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"l2solo/internal/storage"
)

// Supplies, GuildAid and ClanFund adapted to CT0's 1060 healing potion.
// The receipt grants no inventory. Losing it only prevents automatic returns.
const clanSupplyFlag = "L2SOLO_BARTZ_CLAN_SUPPLY"
const clanPotion int32 = 1060

type bartzClanIssue struct {
	leader, object, issued, after int32
	clan                          string
	members                       [3]int32
	check, until                  time.Time
}

func (p *huntingParty) supplyMembers() (ids [3]int32) {
	for i, s := range p.members {
		ids[i] = s.actor.id
	}
	return
}

func (w *worldTrio) tryBartzClanSupply(now time.Time) (*huntingParty, error) {
	return w.clanPlan(now, clanSupplyFlag, &w.clanPlans.supply, w.supplyClan)
}

// Reject split, equipped, linked or altered stacks. Never infer that a
// replacement object in the same character's bag belongs to the clan.
func (s *play) supplyStack(items bag, owner int32) (*held, bool) {
	var v *held
	for i := range items {
		h := &items[i]
		if h.ItemID != clanPotion {
			continue
		}
		if v != nil || h.CharacterID != owner || !s.warehouseAllowed(*h, true) {
			return nil, false
		}
		v = h
	}
	return v, true
}

func (r bartzClanIssue) surplus(p *huntingParty, l, b *play, v *held, now time.Time) int32 {
	if v == nil || v.ObjectID != r.object || r.issued <= 0 || r.leader != l.actor.id || r.clan != l.actor.clan.name || r.members != p.supplyMembers() ||
		now.Before(r.check) || !now.Before(r.until) || v.Quantity > r.after || b.count(57) < max(18000, 700*b.base().level)+30 {
		return 0
	}
	return max(0, min(r.issued, v.Quantity-10))
}

// Prefer settling an outstanding issue before sending a fresh batch.
func (w *worldTrio) supplyMember(p *huntingParty, l *play, n *npc, now time.Time) (*play, int32) {
	var best *play
	shortage := int32(5)
	for _, b := range p.members {
		if b == l || !peerNear(l, b) || b.bartzFundKeeper() != n || b.actor.clan.rank < 1 {
			continue
		}
		v, ok := b.supplyStack(b.bag(), b.actor.id)
		if !ok {
			continue
		}
		record := w.clanPlans.issued[b.actor.id]
		if now.Before(record.until) {
			if amount := record.surplus(p, l, b, v, now); amount > 0 {
				return b, amount
			}
			continue
		}
		if count := b.count(clanPotion); count < shortage && !now.Before(w.peerTrade.bought[[2]int32{b.actor.id, clanPotion}]) {
			best, shortage = b, count
		}
	}
	return best, 0
}

type bartzSupplyMove struct {
	party               *huntingParty
	lead, mate, visitor *play
	keeper              *npc
	back                int32
	action              string
	now                 time.Time
}

func (m *bartzSupplyMove) ready(w *worldTrio) bool {
	l, b, n, s := m.lead, m.mate, m.keeper, m.visitor
	if !w.bartzClanWorkEnabled(clanSupplyFlag) || w.bartzClanParty(m.party, m.now, false) != l || !m.party.clanTeam(l) ||
		n == nil || l.bartzFundKeeper() != n || s.pageSource != n || !hasBypass(s.page, fmt.Sprintf("npc_%d_%s", n.id, m.action)) {
		return false
	}
	if id, err := s.warehouseAccess(n, true, m.back == 0); err != nil || id != l.actor.id {
		return false
	}
	chosen, back := w.supplyMember(m.party, l, n, m.now)
	return chosen == b && back == m.back
}

func (w *worldTrio) supplyClan(p *huntingParty, l *play, now time.Time) (bool, error) {
	d := w.g.defs[clanPotion]
	if l.actor.clan.rank < 1 || !d.stackable || d.potion == nil || d.potion.Power <= 0 || d.noTrade || d.temporary {
		return false, nil
	}
	n := l.bartzFundKeeper()
	if n == nil {
		return false, nil
	}
	b, back := w.supplyMember(p, l, n, now)
	if b == nil {
		return false, nil
	}
	m := bartzSupplyMove{party: p, lead: l, mate: b, visitor: l, keeper: n, back: back, action: "WithdrawC", now: now}
	if back > 0 {
		m.visitor, m.action = b, "DepositC"
	}
	s := m.visitor
	defer func() { s.page, s.pageSource = "", nil }()
	if ok, err := s.bartzWarehouseMenu(n, m.action, now); !ok || err != nil {
		return false, err
	}
	if !m.ready(w) {
		return false, nil
	}

	a, z := l.goodsSnapshot(), b.goodsSnapshot()
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	err := s.commitExchange(ctx, func(ctx context.Context, q *storage.Queries, tx *sql.Tx) error {
		ids, err := q.LockMarketPair(ctx, storage.LockMarketPairParams{CustomerID: l.actor.id, CustomerName: l.user, MerchantID: b.actor.id, MerchantName: b.user})
		if err != nil {
			return err
		}
		if len(ids) != 2 {
			return errRefused
		}
		owner, err := s.warehouseOwner(ctx, tx, true, back == 0)
		if err != nil {
			return err
		}
		if owner != l.actor.id {
			return errRefused
		}
		if err = p.verifyBartzClan(ctx, q, l); err != nil {
			return err
		}
		for _, actor := range []*play{l, b} {
			if err = actor.lockGoods(ctx, q); err != nil {
				return err
			}
		}
		stored, err := s.warehouseStored(ctx, tx, true, owner)
		if err != nil {
			return err
		}
		if !m.ready(w) {
			return errRefused
		}
		if back > 0 {
			return m.deposit(ctx, tx, q, z, stored)
		}
		return m.withdraw(ctx, tx, q, a, z, stored)
	})
	if errors.Is(err, errWarehouseFee) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	// Publish only after commit. The leader's inventory has zero net change.
	if w.clanPlans.issued == nil {
		w.clanPlans.issued = make(map[int32]bartzClanIssue)
	}
	record := w.clanPlans.issued[b.actor.id]
	if back > 0 {
		record.issued = 0
	} else {
		v := z.findItem(clanPotion)
		record = bartzClanIssue{leader: l.actor.id, object: v.ObjectID, issued: v.Quantity - b.count(clanPotion), after: v.Quantity, clan: l.actor.clan.name, members: p.supplyMembers(), check: now.Add(5 * time.Minute), until: now.Add(30 * time.Minute)}
		if w.peerTrade.bought == nil {
			w.peerTrade.bought = make(map[[2]int32]time.Time)
		}
		w.peerTrade.bought[[2]int32{b.actor.id, clanPotion}] = record.until
	}
	w.clanPlans.issued[b.actor.id] = record
	if b.bags == nil {
		b.bags = make(map[int32]bag)
	}
	b.bags[b.actor.id] = z.bag()
	b.publishPeer()
	return true, nil
}

func (m *bartzSupplyMove) withdrawPlan(stored bag) (bag, int32, error) {
	l, b := m.lead, m.mate
	owner := l.actor.id
	v, ok := l.supplyStack(stored, owner)
	if !ok || v == nil || v.Quantity <= 10 || b.count(clanPotion) >= 5 {
		return nil, 0, errRefused
	}
	if _, ok = l.supplyStack(l.bag(), owner); !ok {
		return nil, 0, errRefused
	}
	amount := min(v.Quantity-10, 20-b.count(clanPotion))
	var left bag
	for _, s := range []*play{l, b} {
		stats := s.base()
		from, _, err := s.warehousePlan(true, true, owner, []warehouseMove{{v.ObjectID, amount}}, bag{*v}, stored, s.bag(), warehouseCapacity(true, true, stats.race == 4), stats.maxLoad)
		if err != nil {
			return nil, 0, err
		}
		left = from
	}
	return left, amount, nil
}

// Withdraw into the founder's locked bag, then use the same paired
// inventory exchange as a normal trade. Both steps share one SQL commit.
func (m *bartzSupplyMove) withdraw(ctx context.Context, tx *sql.Tx, q *storage.Queries, a, z *play, stored bag) error {
	left, amount, err := m.withdrawPlan(stored)
	if err != nil {
		return err
	}
	l, b := m.lead, m.mate
	side := warehouseSide{stored: true, clan: true, owner: l.actor.id}
	if err = side.write(ctx, tx, q, stored, left); err != nil {
		return err
	}
	lines := []goodsLine{{item: clanPotion, qty: amount}}
	if err = a.creditGoods(ctx, q, lines, l.base().maxLoad); err != nil {
		return err
	}
	v := a.findItem(clanPotion)
	if v == nil || v.Quantity != l.count(clanPotion)+amount {
		return errRefused
	}
	lines[0].object = v.ObjectID
	if err = exchangeGoods(ctx, q, a, z, lines, nil, l.base().maxLoad, b.base().maxLoad); err != nil {
		return err
	}
	if a.count(clanPotion) != l.count(clanPotion) || z.count(clanPotion) != b.count(clanPotion)+amount {
		return errRefused
	}
	return nil
}

func (m *bartzSupplyMove) depositPlan(stored bag) (bag, bag, error) {
	b, owner := m.mate, m.lead.actor.id
	if _, ok := b.supplyStack(stored, owner); !ok {
		return nil, nil, errRefused
	}
	v, ok := b.supplyStack(b.bag(), b.actor.id)
	if !ok || v == nil || m.back <= 0 || m.back > v.Quantity-10 {
		return nil, nil, errRefused
	}
	quote := *v
	quote.CharacterID = owner
	return b.warehousePlan(true, false, owner, []warehouseMove{{v.ObjectID, m.back}}, bag{quote}, b.bag(), stored, warehouseCapacity(true, false, false), b.base().maxLoad)
}

func (m *bartzSupplyMove) deposit(ctx context.Context, tx *sql.Tx, q *storage.Queries, z *play, stored bag) error {
	from, to, err := m.depositPlan(stored)
	if err != nil {
		return err
	}
	for i, h := range from {
		if h.Quantity == z.bag()[i].Quantity {
			continue
		}
		linked, err := q.MarketPetControl(ctx, h.ObjectID)
		if err != nil {
			return err
		}
		if linked || h.Quantity <= 0 {
			return errRefused
		}
	}
	bagSide := warehouseSide{owner: m.mate.actor.id}
	store := warehouseSide{stored: true, clan: true, owner: m.lead.actor.id}
	if err = bagSide.write(ctx, tx, q, z.bag(), from); err != nil {
		return err
	}
	if err = store.write(ctx, tx, q, stored, to); err != nil {
		return err
	}
	z.bags[m.mate.actor.id] = from
	return nil
}
