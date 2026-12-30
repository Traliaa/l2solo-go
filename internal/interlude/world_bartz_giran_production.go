package interlude

import (
	"math"
	"os"
	"slices"
	"time"
)

func (t *worldTrio) giranProductionEnabled() bool {
	return t.specialtyEnabled() && t.g.report.Warsmith && os.Getenv("L2SOLO_BARTZ_PRODUCTION") == "1"
}

// A confirmed shortage purchase supplies exactly one batch. Never switch
// recipes or consume a different ingredient after the transfer.
func (t *worldTrio) giranBatch(s *play, recipe, material int32, now time.Time) (*huntingParty, craftRecipe) {
	if !t.giranProductionEnabled() || !t.peerFree(s, now) || !giranCenter(position(s.selected)) ||
		!giranSmith(s) || s.sitting || !slices.Contains(s.botBook, recipe) {
		return nil, craftRecipe{}
	}
	r := t.g.recipes[recipe]
	out, ok := t.g.defs[r.Output.ID]
	if !ok || r.ID != recipe || r.Kind != "dwarven" || r.Level < 1 || r.Level > s.craftRank() || r.Cost.MP <= 0 || r.Cost.MP > s.mp ||
		r.Chance <= 0 || r.Chance > 100 || r.Output.ID <= 0 || r.Output.ID == 57 || r.Output.Count <= 0 || out.category == 3 || out.temporary ||
		out.price <= 0 || s.count(r.Output.ID) > 0 || s.missing(r) != 0 || material < 1864 || material > 1873 {
		return nil, craftRecipe{}
	}
	var need int64
	for _, v := range r.Materials {
		if v.ID <= 0 || v.Count <= 0 || v.ID == r.Output.ID {
			return nil, craftRecipe{}
		}
		if v.ID == material {
			need += int64(v.Count)
		}
	}
	if need == 0 || need != int64(s.count(material)) {
		return nil, craftRecipe{}
	}
	for _, p := range t.parties {
		if len(p.members) == 1 && p.members[0] == s && !t.giranTravelBusy(p) && giranSolo(p, s, now) {
			return p, r
		}
	}
	return nil, craftRecipe{}
}

// pollPeer consumes the paid receipt on the world loop before partyTick.
// CT0 RequestRecipeItemMakeSelf owns the DB training/book checks, roll,
// atomic material debit and output, MP cost and committed bag reload.
func (t *worldTrio) finishGiranProduction(s *play, recipe, material int32, now time.Time) error {
	p, r := t.giranBatch(s, recipe, material, now)
	if p == nil || t.g.db == nil {
		return nil
	}
	// Do not run smithCraft again in this gear tick, even on a failed roll.
	if until := now.Add(8 * time.Second); p.nextGear.Before(until) {
		p.nextGear = until
	}
	before := s.mp
	if err := s.process(s.ctx, packet{0xaf}.ints(recipe)); err != nil {
		return err
	}
	s.publishPeer()
	if s.mp != before-r.Cost.MP || s.count(material) != 0 || s.count(r.Output.ID) != r.Output.Count {
		return nil
	}
	return t.listGiranProduct(s, r, now)
}

// Only the identified output can bypass the duplicate requirement.
// Keep intermediate resources, bundles and protected equipment in the bag.
func (t *worldTrio) listGiranProduct(s *play, r craftRecipe, now time.Time) error {
	if r.Output.Count != 1 || !t.peerFree(s, now) || !t.giranQuoter(s) || now.Before(s.bazaar.reopen) ||
		s.actor.roster() != nil || !s.shopSite() || t.g.geo == nil {
		return nil
	}
	v := s.findItem(r.Output.ID)
	if v == nil || !t.peerGearAllowed(s, *v, now) {
		return nil
	}
	at := position(s.selected)
	surface, ok := t.g.geo.nearest(at)
	if !ok || surface.mask != 15 || absDelta(surface.z, at.z) > maxStep {
		return nil
	}
	price := t.giranAsk(v.ItemID, v.def.price, true, t.giranPressure(s, now)[v.ItemID])
	if price < giranFloor(v.def.price) || s.count(57) > math.MaxInt32-price {
		return nil
	}
	return t.admitGiranStall(s, 1, []goodsLine{{object: v.ObjectID, item: v.ItemID, qty: 1, price: price}}, now)
}
