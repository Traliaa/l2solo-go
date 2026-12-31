package interlude

import (
	"context"
	"errors"
	"math"
	"time"

	"l2solo/internal/storage"
)

// All world-one sessions run on the same tick loop. A private commission
// uses the workshop transaction directly: waiting on the other session's
// order channel here would block the seller's tick.
func (t *worldTrio) market(now time.Time) error {
	t.giranPricePulse(now)
	t.giranSupplyPulse(now)
	t.giranResalePulse(now)
	if err := t.bartzGiranTravel(now); err != nil {
		return err
	}
	if err := t.bartzStalls(now); err != nil {
		return err
	}
	t.advanceSquareReply(now)
	if err := t.advanceSquarePurchase(now); err != nil {
		return err
	}
	if err := t.bartzPeerPulse(now); err != nil {
		return err
	}
	if t.peerTrade.pending != nil || t.specialtyLoading() {
		return nil
	}
	if ran, err := t.recipeDepotPulse(now); ran || err != nil {
		return err
	}
	t.squarePulse(now)
	t.streetPulse(now)
	if t.g.server.ID != 1 || !t.g.report.Warsmith || len(t.members) == 0 || now.Before(t.nextMarket) {
		return nil
	}
	t.nextMarket = now.Add(2 * time.Second)
	var smiths []*play
	solo := make(map[*play]bool)
	for _, p := range t.parties {
		if len(p.members) == 1 && p.trip == nil && p.focus == nil && p.members[0].actor.roster() == nil {
			solo[p.members[0]] = true
		}
	}
	opened := false
	for _, s := range t.members {
		if t.giranStalls.travel.trips[s] == nil && s.selected != nil && (s.selected.ClassID == 57 || s.selected.ClassID == 118) && len(s.botBook) > 0 && (s.marketReady(now) || s.openForBusiness()) {
			if !opened && solo[s] && s.stall == nil && s.bazaar.visit == nil && !now.Before(s.bazaar.reopen) && t.campus.town(position(s.selected)) && s.shopSite() {
				if err := s.startBazaar(now); err != nil {
					return err
				}
				opened = s.stall != nil
			}
			smiths = append(smiths, s)
		}
	}
	if len(smiths) == 0 {
		return nil
	}
	for range min(32, len(t.members)) {
		b := t.members[t.marketTurn%len(t.members)]
		t.marketTurn = (t.marketTurn + 1) % len(t.members)
		if t.giranStalls.travel.trips[b] != nil || b.bazaar.visit != nil && !b.bazaar.visit.buyer || !b.marketReady(now) || secondParent(b.selected.ClassID) == 0 || supplyGrade(b.base().level) == "" || b.count(57) < 2 || b.gearUpgrade() != 0 {
			continue
		}
		for _, s := range smiths {
			if s.bazaar.visit != nil && s.bazaar.visit.peer != b || b.bazaar.visit != nil && b.bazaar.visit.peer != s {
				continue
			}
			if b == s || b.peers[s.actor.id].actor != s.actor || s.peers[b.actor.id].actor != b.actor {
				continue
			}
			from, to := position(b.selected), position(s.selected)
			if distance3(from, to) > 150 || !b.game.geo.canSeeTarget(from, to) || !s.shopSite() {
				continue
			}
			if done, err := b.commission(s, now); done || err != nil {
				return err
			}
		}
		if solo[b] && b.bazaar.visit == nil && !now.Before(b.bazaar.retry) && t.campus.matchTown(b, smiths, solo, now) {
			return nil
		}
	}
	return nil
}

func (s *play) marketReady(now time.Time) bool {
	return s.worldBot && s.partyReady(now) && s.shopIdle() && s.stall == nil && s.closingOn == nil && s.botQuarry == nil && s.actor.match.Load() == nil
}

type supplyDeal struct{ item, quantity, cost int32 }

// Buy only the actual deficit, retaining at least one unit for the smith.
// Restricted, quest, non-stackable and unpriced items cannot be offered.
func (b *play) quoteSupply(s *play, r craftRecipe, fee int32) ([]supplyDeal, bool) {
	budget := int64(b.count(57)/2 - fee)
	if budget < 0 {
		return nil, false
	}
	need := map[int32]int64{}
	for _, v := range r.Materials {
		need[v.ID] += int64(v.Count)
	}
	slots := len(b.bag())
	var weight int64
	for _, h := range b.bag() {
		weight += int64(h.Quantity) * int64(h.def.weight)
		if h.EquippedSlot < 0 {
			need[h.ItemID] -= int64(h.Quantity)
		}
	}
	var deals []supplyDeal
	for _, v := range r.Materials {
		id := v.ID
		count := need[id]
		if count <= 0 {
			continue
		}
		d := b.game.defs[id]
		if id == 57 || !d.stackable || d.noSale || d.petRestricted || d.category == 3 || d.price <= 0 || count >= int64(s.count(id)) || count > math.MaxInt32 {
			return nil, false
		}
		price := count * int64(d.price)
		if price > budget {
			return nil, false
		}
		if b.receivingStack(id) == nil {
			slots++
		}
		weight += count * int64(d.weight)
		budget -= price
		need[id] = 0
		deals = append(deals, supplyDeal{id, int32(count), int32(price)})
	}
	limit := 80
	if dwarfCraftLimit(b.selected.ClassID) > 0 {
		limit = 100
	}
	total := int64(b.count(57)/2) - budget
	return deals, int64(s.count(57))+total <= math.MaxInt32 && slots <= limit && weight <= int64(b.base().maxLoad)
}

func (b *play) estimate(s *play) (craftRecipe, int32, []supplyDeal) {
	grade := supplyGrade(b.base().level)
	score := b.candidateScore()
	var best craftRecipe
	var gain int64
	var fee int32
	var buy []supplyDeal
	for _, id := range s.botBook {
		r, ok := b.game.recipes[id]
		d := b.game.defs[r.Output.ID]
		if !ok || r.Level > s.craftRank() || r.Cost.MP > s.mp || d.grade != grade || d.price <= 0 || b.count(r.Output.ID) > 0 {
			continue
		}
		delta := score(r.Output.ID)
		if delta <= 0 || delta < gain || delta == gain && id >= best.ID {
			continue
		}
		price := s.ask(r)
		if s.stall != nil {
			a, listed := s.stall.find(id)
			if !listed {
				continue
			}
			price = a.price
		}
		deals, ok := b.quoteSupply(s, r, price)
		if !ok {
			continue
		}
		best, gain, fee, buy = r, delta, price, deals
	}
	return best, fee, buy
}
func (b *play) commission(s *play, now time.Time) (bool, error) {
	best, fee, buy := b.estimate(s)
	if best.ID == 0 {
		return false, nil
	}
	if len(buy) > 0 {
		err := b.buyMaterials(s, buy)
		if errors.Is(err, errRefused) {
			return false, nil
		}
		return true, err
	}
	if s.count(57) > math.MaxInt32-fee {
		return false, nil
	}
	outcome, err := b.settleOrder(s.actor, listing{best.ID, fee}, best)
	if errors.Is(err, errRefused) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if outcome >= 0 {
		b.endVisit(now)
		s.mp -= best.Cost.MP
		s.bazaar.sale(best.ID)
	}
	if err = b.loadBags(b.ctx); err != nil {
		return true, err
	}
	if err = s.loadBags(s.ctx); err != nil {
		return true, err
	}
	s.publishPeer()
	b.publishPeer()
	return true, nil
}

func (b *play) buyMaterials(s *play, deals []supplyDeal) error {
	var total int32
	for _, v := range deals {
		total += v.cost
	}
	if total <= 0 || total > b.count(57)/2 || s.count(57) > math.MaxInt32-total {
		return errRefused
	}
	err := b.exchange(func(ctx context.Context, q *storage.Queries) error {
		ids, err := q.LockWorkshopParticipants(ctx, storage.LockWorkshopParticipantsParams{BuyerID: b.actor.id, BuyerName: b.user, SellerID: s.actor.id, SellerName: s.user})
		if err != nil {
			return err
		}
		if len(ids) != 2 {
			return errRefused
		}
		if err = b.spend(ctx, q, b.findItem(57), total); err != nil {
			return err
		}
		for _, v := range deals {
			if err = s.spend(ctx, q, s.findItem(v.item), v.quantity); err != nil {
				return err
			}
			if err = q.RecordBotPrice(ctx, storage.RecordBotPriceParams{Actor: s.actor.id, Kind: "ask", Product: v.item, UnitPrice: v.cost / v.quantity, Quantity: v.quantity, Rate: 100}); err != nil {
				return err
			}
			if err = b.give(ctx, q, v.item, v.quantity); err != nil {
				return err
			}
		}
		return s.give(ctx, q, 57, total)
	})
	if err != nil {
		return err
	}
	return s.loadBags(s.ctx)
}
