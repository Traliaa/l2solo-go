package interlude

import (
	"testing"

	"l2solo/internal/storage"
)

// stock is the saved D balance plus the ten D already paid per ring.
// Re-enter between every action using only the committed inventory and book.
func TestQARingRecovery(t *testing.T) {
	for stock := int32(0); stock < 70; stock++ {
		for _, alternate := range []bool{false, true} {
			s, m := qaAfterRings(t, stock)
			start := s.count(3139)
			var received, cost, orders int32
			for _, id := range []int32{847, 890, 604, 40} {
				d := s.game.defs[id]
				last := d.slot + 1
				if d.category == 1 {
					last = d.slot
					d.stats = map[string]int32{"pDef": 20}
				}
				for slot := d.slot; slot <= last; slot++ {
					s.bags[1] = append(s.bags[1], held{storage.InterludeItem{CharacterID: 1, ObjectID: 100 + slot, ItemID: id, Quantity: 1, EquippedSlot: slot}, d})
				}
			}
			for action := int32(0); action < 10 && s.count(3139) < 7; action++ {
				s.mp = 100
				step := s.qaCrystalHunt(m)
				if s.count(1458) < 10 {
					if len(step.mobs) == 0 {
						t.Fatal("no source", stock, alternate, s.qaCrystalNeed())
					}
					n := m.byID[step.mobs[0]][0]
					s.qaCrystal = s.qaCrystalTarget(m, n, step.crystal)
					id := step.crystal
					if alternate && s.qaCrystal.alternate != 0 {
						id = s.qaCrystal.alternate
					}
					drop := &pile{source: n.id, owner: 1, item: id, count: 1, saved: true, token: "solo"}
					s.qaMarkDrop([]*pile{drop})
					h := held{storage.InterludeItem{CharacterID: 1, ObjectID: 900 + action, ItemID: id, Quantity: 1, EquippedSlot: -1}, s.game.defs[id]}
					s.bags[1] = append(s.bags[1], h)
					s.qaReceiveDrop(drop, h.InterludeItem)
					if stock == 1 && action == 0 {
						// Disconnect before conversion. The old instance stays in the bag
						// but only another confirmed drop can be used after reconnecting.
						next := qaArtisanFixture(t)
						next.journal = s.journal
						next.botBook = append([]int32{}, s.botBook...)
						next.bags[1] = append(bag(nil), s.bag()...)
						m = qaCruma(t, next)
						if next.qaSpareCrystal(&h) || next.qaCrystalHunt(m).crystal == 0 {
							t.Fatal("interrupted pickup")
						}
						s = next
						continue
					}
					if !s.qaSpareCrystal(&h) {
						t.Fatal("blocked", stock, id)
					}
					// Changing the balance invalidates this dedicated gathering trip.
					if v := s.findItem(1458); v != nil {
						v.Quantity++
						if s.qaSpareCrystal(&h) {
							t.Fatal("stale deficit", stock)
						}
						v.Quantity--
					}
					out, qty, rank := h.crystalYield()
					if out != 1458 || rank != 1 {
						t.Fatal("yield", id)
					}
					received += qty
					cost += h.def.price
					s.bags[1] = s.bag()[:len(s.bag())-1]
					if v := s.findItem(out); v != nil {
						v.Quantity += qty
					} else {
						s.bags[1] = append(s.bags[1], held{storage.InterludeItem{CharacterID: 1, ObjectID: 1458, ItemID: out, Quantity: qty, EquippedSlot: -1}, s.game.defs[out]})
					}
					if s.qaSpareCrystal(&h) {
						t.Fatal("repeated conversion")
					}
				} else {
					if step.crystal != 0 {
						t.Fatal("unnecessary conversion", stock)
					}
					r, scroll := s.smithOrder()
					if r.ID != 315 || scroll != nil {
						t.Fatal("order", stock)
					}
					debits, err := s.recipeDebits(r)
					if err != nil {
						t.Fatal(err)
					}
					for _, d := range debits {
						d.item.Quantity -= d.amount
					}
					if v := s.findItem(r.Output.ID); v != nil {
						v.Quantity += r.Output.Count
					} else {
						s.bags[1] = append(s.bags[1], held{storage.InterludeItem{CharacterID: 1, ObjectID: 3139, ItemID: r.Output.ID, Quantity: r.Output.Count, EquippedSlot: -1}, s.game.defs[r.Output.ID]})
					}
					s.recipeCommitted(0xaf, r, s.botBook)
					if s.mp != 0 {
						t.Fatal("MP", s.mp)
					}
					orders++
				}
				next := qaArtisanFixture(t)
				next.journal = s.journal
				next.botBook = append([]int32{}, s.botBook...)
				next.bags[1] = nil
				for _, h := range s.bag() {
					if h.Quantity > 0 {
						next.bags[1] = append(next.bags[1], h)
					}
				}
				if next.qaSpareCrystal(&held{InterludeItem: s.qaCrystal.receipt, def: s.game.defs[s.qaCrystal.item]}) {
					t.Fatal("reused receipt")
				}
				s = next
				m = qaCruma(t, s)
			}
			for _, plan := range []struct{ qty, price int32 }{{32, 18000}, {38, 20900}, {48, 26900}, {64, 36000}, {70, 38900}, {76, 41800}, {80, 44900}} {
				if plan.qty >= 80-stock {
					if received != plan.qty || cost != plan.price {
						t.Fatal("cost", stock, alternate, received, cost, plan)
					}
					break
				}
			}
			if stock == 1 {
				found := false
				for _, h := range s.bag() {
					if h.ObjectID == 900 && h.EquippedSlot == -1 && h.Quantity == 1 {
						found = true
					}
				}
				if !found {
					t.Fatal("old loot lost")
				}
			}
			if orders != 7-start || s.count(3139) != 7 || s.count(1458) != stock+received-70 || s.count(3134) != 0 || s.count(3138) != 0 || s.finalRecipe().ID != 0 || s.qaCrystalHunt(m).crystal != 0 {
				t.Fatal("balance", stock, alternate, orders, s.count(1458))
			}
		}
	}
}

func TestQARingGuards(t *testing.T) {
	s, m := qaAfterRings(t, 1)
	for _, id := range []int32{3122, 3134, 3138} {
		h := s.findItem(id)
		h.Quantity--
		if s.qaCrystalHunt(m).crystal != 0 {
			t.Fatal("missing at hand-in", id)
		}
		h.Quantity++
	}
	s.botBook = nil
	if s.qaCrystalHunt(m).crystal != 0 {
		t.Fatal("missing scroll")
	}
	s.bags[1] = append(s.bags[1], held{InterludeItem: storage.InterludeItem{CharacterID: 1, ObjectID: 3024, ItemID: 3024, Quantity: 1, EquippedSlot: -1}})
	s.botBook = make([]int32, s.craftLimit())
	if s.qaCrystalHunt(m).crystal != 0 {
		t.Fatal("book full")
	}
	s.botBook = []int32{}
	if s.qaCrystalHunt(m).crystal != 847 {
		t.Fatal("available scroll")
	}
	delete(m.drops, 890)
	if s.qaCrystalHunt(m).crystal != 0 {
		t.Fatal("missing second source")
	}
	// A 38-D armor piece would be cheaper, but cannot be sacrificed
	// without a stronger replacement. The 48-D drop is safely covered.
	s, m = qaAfterRings(t, 43)
	d := s.game.defs[847]
	for slot := int32(1); slot <= 2; slot++ {
		s.bags[1] = append(s.bags[1], held{storage.InterludeItem{CharacterID: 1, ObjectID: 400 + slot, ItemID: 847, Quantity: 1, EquippedSlot: slot}, d})
	}
	if step := s.qaCrystalHunt(m); step.crystal != 847 {
		t.Fatal("unusable armor", step)
	}
	s.findItem(1458).Quantity = 10
	if s.qaCrystalHunt(m).crystal != 0 {
		t.Fatal("craft affordable ring first")
	}
}
