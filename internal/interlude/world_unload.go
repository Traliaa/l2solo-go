package interlude

import (
	"fmt"
	"math"
	"time"

	pop "l2solo/internal/bots/population"
)

// A trip is a quote, not an inventory reservation. Recheck all instances
// at the counter and never transfer proceeds until RequestSellItem commits.
type lootSale struct {
	campus *courseMap
	vendor *npc
	lines  []pop.SaleLine
	sent   bool
}

func (s *play) inventoryPressure() bool {
	limit := 80
	if dwarfCraftLimit(s.selected.ClassID) > 0 {
		limit = 100
	}
	if len(s.bag()) >= limit-5 {
		return true
	}
	capacity := int64(s.base().maxLoad)
	if capacity <= 0 {
		return false
	}
	remaining := (capacity*4 + 4) / 5
	for _, h := range s.bag() {
		remaining -= int64(h.Quantity) * int64(h.def.weight)
		if remaining <= 0 {
			return true
		}
	}
	return false
}

// Only ordinary low-grade drops with a strictly better replacement already
// worn are junk. Unknowns, materials, recipes, consumables and future gear
// never enter the NPC sale pool, even when the bag is full.
func (m *courseMap) disposable(h held, worn map[int32]held) bool {
	d, id := h.def, h.ItemID
	if h.EquippedSlot >= 0 || h.Quantity != 1 || h.EnchantLevel != 0 || h.ObjectID <= 0 || d.price < 2 || d.price > 50000 || d.stackable || d.slot < 0 || d.slot >= 13 || d.noSale || d.noDrop || d.noTrade || d.noDestroy || d.category == 3 || d.petRestricted || d.petSpecies != "" || d.handler != "" || d.etcType != "" || d.nonCombatRod || d.lure || d.arrow || d.bow || d.potion != nil || len(d.herb) > 0 {
		return false
	}
	if len(m.drops[id])+len(m.spoil[id]) == 0 || m.ingredients[id] || id >= 3026 && id <= 3029 || id == 4665 || !wearableGrade(d.grade, 20) {
		return false
	}
	other, ok := worn[d.slot]
	if !ok || other.ItemID == id || other.def.mask != d.mask || other.def.category == 3 || shotGrade[other.def.grade] <= shotGrade[d.grade] {
		return false
	}
	if d.slot == 7 {
		return d.weaponType != "" && d.weaponType == other.def.weaponType && d.stats["pAtk"] > 0 && d.stats["pAtkSpd"] > 0 && d.stats["pAtkRange"] > 0
	}
	return d.kind == 1 && d.category == 1 && (d.stats["pDef"] > 0 || d.stats["mDef"] > 0 || d.stats["sDef"] > 0)
}

func (s *play) lootPlan(m *courseMap) pop.EconomyPlan {
	b := s.bag()
	kit := s.bartzKit()
	var spare map[int32]int32
	if kit {
		slots, weight := s.kitRoom()
		if slots >= 5 && (weight > 0 || s.base().maxLoad <= 0) {
			return pop.EconomyPlan{}
		}
		spare = s.kitSpares()
	}
	var worn = map[int32]held{}
	for _, h := range b {
		if h.EquippedSlot >= 0 {
			worn[h.EquippedSlot] = h
		}
	}
	var view pop.EconomyView
	view.Slots = len(b)
	supplies := pop.Supplies{Bag: pop.Inventory{}, Wallet: int64(s.count(57))}
	score := s.gearEvaluator()
	for i, h := range b {
		if !m.disposable(h, worn) || h.ObjectID == s.petControl || h.CharacterID != s.selected.ObjectID || score(&b[i]) >= 0 || kit && !kitSurplus(h, spare) {
			continue
		}
		id := int(h.ItemID)
		supplies.Bag[id]++
		kind := "Armor.Surplus"
		if h.def.slot == 7 {
			kind = "Weapon.Surplus"
		}
		view.Loot = append(view.Loot, pop.Loot{Instance: int64(h.ObjectID), Item: id, Kind: kind, Amount: 1, Base: int64(h.def.price), Grade: int(shotGrade[h.def.grade]), Tradable: true, NPCOnly: true})
	}
	if len(view.Loot) == 0 {
		return pop.EconomyPlan{}
	}
	plan := (pop.Hunter{ID: int64(s.selected.ObjectID), Level: int(s.base().level), ClassID: int(s.selected.ClassID)}).PlanEconomy(supplies, pop.Market{}, view)
	if kit {
		s.limitKitSale(&plan)
	}
	return plan
}

func (s *play) canUnload(now time.Time) bool {
	return s.worldBot && s.game.server.ID == 1 && s.ownsCharacter() && s.partyReady(now) && s.auto == nil && s.closingOn == nil && s.actor.match.Load() == nil && s.stall == nil && s.store == nil && s.bazaar.visit == nil && s.botQuarry == nil && !s.controlled(now, false)
}

func (t *huntingParty) dispatchUnload(now time.Time) bool {
	m := t.campus
	if m == nil || len(m.buyers) == 0 || t.trip != nil {
		return false
	}
	for i := range t.members {
		index := (t.turn + i) % len(t.members)
		s := t.members[index]
		if now.Before(s.nextUnload) || !s.canUnload(now) || s.qaHunting(now) && !s.inventoryPressure() {
			continue
		}
		s.nextUnload = now.Add(5 * time.Second)
		plan := s.lootPlan(m)
		if len(plan.Sell) == 0 || !t.safeDeparture() {
			continue
		}
		distance := 12000.0
		if !s.inventoryPressure() && plan.Cleanup == "" && s.count(57) > 0 {
			distance = 220
		}
		var run *supplyRun
		for _, n := range m.buyers {
			d := distance3(position(s.selected), n.location())
			if d > distance || d == distance && run != nil && n.id >= run.vendor.id {
				continue
			}
			if r := s.saleRoute(m, n, now); r != nil {
				run, distance = r, d
			}
		}
		if run == nil {
			continue
		}
		s.nextUnload = now.Add(2 * time.Minute)
		sale := &lootSale{campus: m, vendor: run.vendor, lines: plan.Sell}
		step := dialog(run.vendor.data.ID, fmt.Sprintf("npc_%d_Sell", run.vendor.id))
		step.restock, step.sale = run, sale
		t.turn = (index + 1) % len(t.members)
		t.trip = &courseTrip{actor: s, step: step, target: run.vendor, until: now.Add(8 * time.Minute)}
		return true
	}
	return false
}

func (v *lootSale) execute(s *play, n *npc) error {
	if v.sent || n != v.vendor || !s.selling || s.merchant != n.id || s.shop != 0 || !s.ownsCharacter() {
		return nil
	}
	v.sent = true
	valid := map[int64]pop.SaleLine{}
	for _, line := range s.lootPlan(v.campus).Sell {
		valid[line.Instance] = line
	}
	var rows packet
	room := int64(math.MaxInt32) - int64(s.count(57))
	for _, line := range v.lines {
		if valid[line.Instance] != line || line.Unit > room || len(rows) >= 1200 {
			continue
		}
		delete(valid, line.Instance)
		rows = rows.ints(int32(line.Instance), int32(line.Item), 1)
		room -= line.Unit
	}
	if len(rows) == 0 {
		return nil
	}
	before := s.count(57)
	err := s.process(s.ctx, append(packet{0x1e}.ints(0, int32(len(rows)/12)), rows...))
	if err == nil && s.bartzKit() && s.count(57) > before {
		s.nextSupply = time.Time{}
	}
	return err
}
