package interlude

import (
	"testing"
	"time"

	"l2solo/internal/storage"
)

// Mirror the ordinary Cruma Marshlands drop groups, not the spoil table.
func qaCruma(t *testing.T, s *play) *courseMap {
	t.Helper()
	s.game.defs[604] = itemDef{slot: 9, mask: 512, category: 1, grade: "D", price: 20900, crystalBase: 38, stats: map[string]int32{"pDef": 19}}
	s.game.defs[40] = itemDef{slot: 12, mask: 4096, category: 1, grade: "D", price: 20900, crystalBase: 38, stats: map[string]int32{"pDef": 19}}
	ant := &npc{id: 71, data: &npcData{ID: 20228, Level: 28, Type: "Monster", Groups: []dropGroup{{Chance: .1506, Items: []dropEntry{{847, 1, 1, 30.8101}, {890, 1, 1, 46.0823}}}}}}
	leech := &npc{id: 72, data: &npcData{ID: 20225, Level: 25, Type: "Monster", Groups: []dropGroup{{Chance: .094, Items: []dropEntry{{40, 1, 1, 50}, {604, 1, 1, 50}}}}}}
	ant.data.Reward.XP, leech.data.Reward.XP = 10, 10
	s.game.npcs = cells{cellID(ant.point): {ant, leech}}
	m := &courseMap{populationSecond: true}
	m.index(s.game)
	return m
}

// Reconstruct the persisted bag after all affordable rings have been
// crafted. Neither a receipt nor the previous course survives admission.
func qaAfterRings(t *testing.T, stock int32) (*play, *courseMap) {
	t.Helper()
	s := qaSmithFixture(t)
	rings := min(7, stock/10)
	for id, n := range map[int32]int32{3139: rings, 1458: stock - 10*rings} {
		if n > 0 {
			s.bags[1] = append(s.bags[1], held{InterludeItem: storage.InterludeItem{CharacterID: 1, ObjectID: id, ItemID: id, Quantity: n, EquippedSlot: -1}})
		}
	}
	s.findItem(3134).Quantity -= rings
	s.findItem(3138).Quantity -= rings
	return s, qaCruma(t, s)
}

func TestQACrystalRemainders(t *testing.T) {
	for _, tc := range []struct{ stock, need, item int32 }{
		{0, 80, 847}, {10, 70, 890}, {20, 60, 890}, {32, 48, 847}, {48, 32, 890},
		{42, 38, 604}, {70, 0, 0}, {80, 0, 0},
	} {
		s, m := qaAfterRings(t, tc.stock)
		if got := s.qaCrystalNeed(); got != tc.need {
			t.Fatal(tc, got)
		}
		if got := s.qaCrystalHunt(m); got.crystal != tc.item {
			t.Fatal(tc, got)
		}
		if tc.stock == 0 {
			delete(m.drops, 890)
			if s.qaCrystalHunt(m).crystal != 0 {
				t.Fatal("incomplete pair")
			}
		}
	}
	for _, amounts := range [][3]int32{{0, 48, 32}, {0, 32, 48}, {10, 32, 38}, {10, 38, 32}} {
		stock := amounts[0]
		for _, amount := range amounts[1:] {
			s, _ := qaAfterRings(t, stock)
			if !qaCrystalPart(s.qaCrystalNeed(), amount) {
				t.Fatal(amounts, stock)
			}
			stock += amount
		}
		s, _ := qaAfterRings(t, stock)
		if s.count(3139) != 7 || s.count(1458) != 10 || s.finalRecipe().ID != 0 {
			t.Fatal("key reserve", amounts)
		}
	}
}

func TestQACrystalAutoPickup(t *testing.T) {
	for _, tc := range []struct{ stock, mob, id int32 }{{0, 20228, 847}, {0, 20228, 890}, {42, 20225, 604}, {42, 20225, 40}} {
		s, m := qaAfterRings(t, tc.stock)
		s.writes = nil
		s.game.autoLoot = true
		n := m.byID[tc.mob][0]
		step := s.qaCrystalHunt(m)
		if len(step.mobs) != 1 || step.mobs[0] != tc.mob {
			t.Fatal(tc, step)
		}
		s.qaCrystal = s.qaCrystalTarget(m, n, step.crystal)
		before := qaObjective(216, 6, s.count)
		drop := &pile{source: n.id, owner: 1, item: tc.id, count: 1, saved: true, token: "solo"}
		s.dispatchLoot([]*pile{drop})
		queued := s.game.ground.takePending(1, time.Now())
		if len(queued) != 1 || queued[0] != drop || s.qaCrystal.drop != drop || s.qaCrystal.receipt.ObjectID != 0 {
			t.Fatal("pending", tc)
		}
		row := storage.InterludeItem{CharacterID: 1, ObjectID: 900, ItemID: tc.id, Quantity: 1, EquippedSlot: -1}
		s.qaReceiveDrop(drop, row)
		h := held{row, s.game.defs[tc.id]}
		s.bags[1] = append(s.bags[1], h)
		if s.qaSpareCrystal(&h) || qaObjective(216, 6, s.count).advances(before) {
			t.Fatal("loot alone", tc)
		}
		if h.def.category == 1 {
			better := h
			better.ObjectID, better.EquippedSlot = 901, h.def.slot
			s.bags[1] = append(s.bags[1], better)
			if s.qaSpareCrystal(&h) {
				t.Fatal("equal armor")
			}
			s.bag()[len(s.bag())-1].def.stats = map[string]int32{"pDef": 20}
			if !s.qaSpareCrystal(&h) {
				t.Fatal("surplus", tc)
			}
		}
		var w qaWatch
		now := time.Now()
		p := qaProgress{class: 56, level: 36, quest: 216, stage: 6, goal: before}
		w.observe(now, qaPaths[4], p)
		for i := 1; i <= qaLimit; i++ {
			p.goal = qaObjective(216, 6, s.count)
			if reason, stop := w.observe(now.Add(time.Duration(i)*qaInterval), qaPaths[4], p); reason != "no_progress" || stop != (i == qaLimit) {
				t.Fatal(i, reason, stop)
			}
		}
	}
}

func TestQACrystalInvalidAlternate(t *testing.T) {
	s, m := qaAfterRings(t, 42)
	n := m.byID[20225][0]
	valid := s.game.defs[40]
	gloves := &pile{source: n.id, owner: 1, item: 604, count: 1, saved: true, token: "gloves"}
	boots := &pile{source: n.id, owner: 1, item: 40, count: 1, saved: true, token: "boots"}
	for _, bad := range []string{"price", "slot", "trade"} {
		d := valid
		switch bad {
		case "price":
			d.price = 26901
		case "slot":
			d.slot = 9
		case "trade":
			d.noTrade = true
		}
		s.game.defs[40] = d
		for _, drops := range [][]*pile{{boots, gloves}, {gloves, boots}} {
			step := s.qaCrystalHunt(m)
			s.qaCrystal = s.qaCrystalTarget(m, n, step.crystal)
			s.qaMarkDrop(drops)
			if step.crystal != 604 || s.qaCrystal.alternate != 0 || s.qaCrystal.drop != gloves {
				t.Fatal(bad, s.qaCrystal)
			}
		}
	}
	for _, need := range []int32{60, 10} {
		for _, v := range qaCrystalSources {
			if qaCrystalPart(need, v.yield) {
				t.Fatal("unfillable remainder", need, v)
			}
		}
	}
}
