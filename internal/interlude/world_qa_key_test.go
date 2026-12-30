package interlude

import (
	"fmt"
	"testing"

	"l2solo/internal/storage"
)

// A fresh play sees the committed bag and recipe book, never the pickup
// authorization. The fixture starts after the stage-seven hunt in Q221.
func TestQAKeyRecovery(t *testing.T) {
	for stock := int32(0); stock <= 10; stock++ {
		t.Run(fmt.Sprint(stock), func(t *testing.T) {
			login := func(b bag, book []int32) *play {
				s := qaArtisanFixture(t)
				s.selected.Xp = 3800
				s.journal[216], s.journal[221] = -1, 8
				s.bags[1] = append(bag(nil), b...)
				s.botBook = append([]int32{}, book...)
				s.mp = 100
				return s
			}
			s := login(nil, nil)
			ring := s.game.defs[890]
			add := func(id, obj, qty, slot int32) {
				if qty > 0 {
					s.bags[1] = append(s.bags[1], held{storage.InterludeItem{CharacterID: 1, ObjectID: obj, ItemID: id, Quantity: qty, EquippedSlot: slot}, s.game.defs[id]})
				}
			}
			add(890, 11, 1, 4)
			add(890, 12, 1, 5)
			add(890, 13, 1, -1) // Old spare must survive even when it is first in the bag.
			add(3119, 14, 1, -1)
			add(3272, 15, 1, -1)
			add(57, 16, 777, -1)
			add(1458, 17, stock, -1)
			for _, v := range []craftItem{{3273, 20}, {3274, 10}, {3275, 10}} {
				add(v.ID, v.ID, v.Count, -1)
			}
			if stock%2 == 0 {
				add(3023, 3023, 1, -1)
			} else {
				s.botBook = []int32{314}
			}
			n := &npc{id: 71, data: &npcData{ID: 20228, Level: 28, Type: "Monster"}}
			n.data.Reward.XP = 10
			m := &courseMap{drops: map[int32][]int32{847: {20228}, 890: {20228}}, byID: map[int32][]*npc{20228: {n}}}
			if s.qaCrystalNeed() != 10-stock {
				t.Fatal("deficit", s.qaCrystalNeed())
			}
			step := s.qaCrystalHunt(m)
			if stock < 10 {
				if step.crystal != 890 || len(step.mobs) != 1 || step.mobs[0] != 20228 {
					t.Fatal("no recovery", step)
				}
				if s.qaCrystalTarget(m, n, 847).source != 0 {
					t.Fatal("unapproved source")
				}
				for _, id := range []int32{3119, 3272, 3273, 3274, 3275} {
					h := s.findItem(id)
					h.Quantity--
					if s.qaCrystalHunt(m).crystal != 0 {
						t.Fatal("incomplete trial", id)
					}
					h.Quantity++
				}
				if stock%2 == 0 {
					s.botBook = make([]int32, s.craftLimit())
					if s.qaCrystalHunt(m).crystal != 0 {
						t.Fatal("full book")
					}
					s.botBook = []int32{}
				}
				if s.qaSpareCrystal(s.findItem(890)) {
					t.Fatal("old spare")
				}
				s.qaCrystal = s.qaCrystalTarget(m, n, step.crystal)
				if s.qaCrystal.alternate != 0 {
					t.Fatal("expensive alternate")
				}
				drop := &pile{source: n.id, owner: 1, item: 890, count: 1, saved: true, token: "solo"}
				s.qaMarkDrop([]*pile{drop})
				add(890, 99, 1, -1)
				h := &s.bag()[len(s.bag())-1]
				s.qaReceiveDrop(drop, h.InterludeItem)
				if !s.qaSpareCrystal(h) || s.qaSpareCrystal(s.findItem(890)) {
					t.Fatal("wrong receipt")
				}
				stale := login(s.bag(), s.botBook)
				if stale.qaSpareCrystal(&stale.bag()[len(stale.bag())-1]) || stale.qaCrystalHunt(m).crystal != 890 {
					t.Fatal("receipt survived relog")
				}
				s.journal[221] = 9
				if s.qaSpareCrystal(h) {
					t.Fatal("changed stage")
				}
				s.journal[221] = 8
				s.bags[1][0].EquippedSlot = -1
				if s.qaSpareCrystal(h) {
					t.Fatal("missing paired ring")
				}
				s.bags[1][0].EquippedSlot = 4
				id, yield, rank := h.crystalYield()
				if id != 1458 || yield != 32 || rank != 1 || ring.price != 18000 {
					t.Fatal("wrong exchange")
				}
				// Model one committed debit of object 99 and the complete stack credit.
				spent := *h
				s.bags[1] = s.bag()[:len(s.bag())-1]
				if stack := s.findItem(id); stack != nil {
					stack.Quantity += yield
				} else {
					add(id, 17, yield, -1)
				}
				if s.qaSpareCrystal(&spent) {
					t.Fatal("repeated conversion")
				}
			} else if step.crystal != 0 {
				t.Fatal("unnecessary hunt")
			}
			s = login(s.bag(), s.botBook)
			if s.qaCrystalHunt(m).crystal != 0 {
				t.Fatal("second hunt")
			}
			r, scroll := s.smithOrder()
			if r.ID != 314 {
				t.Fatal("key unavailable")
			}
			if scroll != nil {
				scroll.Quantity--
				s.recipeCommitted(0x14, r, append(s.botBook, r.ID))
			}
			debits, err := s.recipeDebits(r)
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range debits {
				d.item.Quantity -= d.amount
			}
			add(r.Output.ID, 100, r.Output.Count, -1)
			s.recipeCommitted(0xaf, r, s.botBook)
			if s.mp != 0 {
				t.Fatal("MP", s.mp)
			}
			var saved bag
			for _, h := range s.bag() {
				if h.Quantity > 0 {
					saved = append(saved, h)
				}
			}
			s = login(saved, s.botBook)
			want := stock + 32 - 10
			if stock == 10 {
				want = 0
			}
			if s.findItem(890) == nil || s.count(1458) != want || s.count(3030) != 1 || s.count(57) != 777 || s.findItem(890).ObjectID != 13 || s.count(3023) != 0 {
				t.Fatal("wrong balance", s.bag())
			}
			if order, _ := s.smithOrder(); order.ID != 0 || s.qaCrystalHunt(m).crystal != 0 {
				t.Fatal("replayed key")
			}
		})
	}
}
