package interlude

import (
	"strings"
	"testing"

	"l2solo/internal/storage"
)

// The ledger models committed inventory and MP between commands. Combat
// rewards, regeneration and persistence are deterministic test boundaries.
func TestSmithObjectives(t *testing.T) {
	t.Run("empty", func(t *testing.T) { checkSmithObjectives(t, 0) })
	t.Run("one_saved_crystal", func(t *testing.T) { checkSmithObjectives(t, 1) })
}

func checkSmithObjectives(t *testing.T, saved int32) {
	t.Helper()
	s := qaArtisanFixture(t)
	s.selected.Xp = 4000
	s.game.defs[3139] = itemDef{stackable: true}
	s.game.defs[3030] = itemDef{stackable: true}
	items := map[int32]int32{1458: saved}
	var worn bag
	for _, id := range []int32{847, 890} {
		d := s.game.defs[id]
		for slot := d.slot; slot <= d.slot+1; slot++ {
			worn = append(worn, held{storage.InterludeItem{CharacterID: 1, ObjectID: 100 + slot, ItemID: id, Quantity: 1, EquippedSlot: slot}, d})
		}
	}
	// Only the relevant rows of the CT0 20079 and 20228 drop tables.
	ant := &npc{id: 70, data: &npcData{ID: 20079, Level: 30, Type: "Monster", Groups: []dropGroup{
		{Chance: 70, Items: []dropEntry{{57, 187, 373, 100}}},
		{Chance: 14.235, Items: []dropEntry{{1867, 1, 1, 36.9737}}},
	}}}
	n := &npc{id: 71, data: &npcData{ID: 20228, Level: 28, Type: "Monster", Groups: []dropGroup{
		{Chance: .1506, Items: []dropEntry{{847, 1, 1, 30.8101}, {890, 1, 1, 46.0823}}},
	}}}
	ant.data.Reward.XP, n.data.Reward.XP = 10, 10
	m := &courseMap{drops: map[int32][]int32{57: {20079}, 1867: {20079}, 847: {20228}, 890: {20228}}, byID: map[int32][]*npc{20079: {ant}, 20228: {n}}}
	loot := func(source *npc, id, amount int32) *pile {
		t.Helper()
		// One reward per group at x1. Miss 847 to exercise the later
		// 890 row, while passing the level gate on both attempts.
		draw := 0
		for _, v := range source.data.roll(s.base().level, func() float64 {
			draw++
			if id == 890 && draw == 2 {
				return .99
			}
			return 0
		}) {
			if v.ID == id && v.Min <= amount && amount <= v.Max {
				return &pile{source: source.id, owner: 1, item: v.ID, count: amount, saved: true, token: "committed"}
			}
		}
		t.Fatalf("no drop %d x %d from %d", id, amount, source.data.ID)
		return nil
	}
	var spentMP, crystals, fees, skins int32
	for i, q := range []int32{216, 221, 231} {
		stage := int32(0)
		for j := 0; j < 300 && stage >= 0; j++ {
			s.journal[q] = dwarfCond(q, stage)
			s.bags[1] = append(bag(nil), worn...)
			for id, v := range items {
				if v > 0 {
					s.bags[1] = append(s.bags[1], held{storage.InterludeItem{CharacterID: 1, ObjectID: id, ItemID: id, Quantity: v, EquippedSlot: -1}, s.game.defs[id]})
				}
			}
			if id := s.smithSupply(); id != 0 {
				step := s.gather(m, id)
				if len(step.mobs) != 1 || step.mobs[0] != ant.data.ID {
					t.Fatal("no supply", id)
				}
				amount := int32(1)
				if id == 57 {
					amount = 250
					fees += amount
				} else {
					skins++
				}
				drop := loot(ant, id, amount)
				items[drop.item] += drop.count
				continue
			}
			if r := s.finalRecipe(); r.ID != 0 {
				if s.missing(r) == 1458 {
					step := s.qaCrystalHunt(m)
					if len(step.mobs) != 1 || step.mobs[0] != n.data.ID {
						t.Fatal("no crystal hunt", s.qaCrystalNeed(), items)
					}
					id := step.crystal
					s.qaCrystal = s.qaCrystalTarget(m, n, id)
					drop := loot(n, id, 1)
					s.qaMarkDrop([]*pile{drop})
					row := storage.InterludeItem{CharacterID: 1, ObjectID: id, ItemID: id, Quantity: 1, EquippedSlot: -1}
					s.bags[1] = append(s.bags[1], held{row, s.game.defs[id]})
					s.qaReceiveDrop(drop, row)
					h := s.findItem(id)
					if !s.qaSpareCrystal(h) {
						t.Fatal("unapproved loot", id)
					}
					out, amount, rank := h.crystalYield()
					if rank != 1 || out != 1458 {
						t.Fatal("yield", out, rank)
					}
					items[out] += amount
					crystals += amount
					s.qaCrystal = qaCrystalRun{}
					if s.qaSpareCrystal(h) {
						t.Fatal("replayed drop")
					}
					continue
				}
				s.mp = 99
				if order, _ := s.smithOrder(); order.ID != 0 {
					t.Fatal("low MP")
				}
				s.mp = 100
				order, scroll := s.smithOrder()
				if order.ID != r.ID || order.Chance != 100 {
					t.Fatal("missing order", r.ID, s.missing(r), items)
				}
				if scroll != nil {
					items[scroll.ItemID]--
					s.recipeCommitted(0x14, r, append(s.botBook, r.ID))
					if s.mp != 100 {
						t.Fatal("registration spent MP")
					}
					if r.canRegister(s.botBook, s.craftLimit(), scroll) {
						t.Fatal("duplicate registration")
					}
					continue
				}
				debits, err := s.recipeDebits(order)
				if err != nil {
					t.Fatal(err)
				}
				for _, d := range debits {
					items[d.item.ItemID] -= d.amount
					if items[d.item.ItemID] < 0 {
						t.Fatal("overdraw", d)
					}
				}
				items[order.Output.ID] += order.Output.Count
				s.recipeCommitted(0xaf, order, s.botBook)
				if s.mp != 0 {
					t.Fatal("craft MP", s.mp)
				}
				spentMP += 100 - s.mp
				continue
			}
			if q == 216 && stage == 6 || q == 221 && stage == 8 {
				if items[3139] != 7 && q == 216 || items[3030] != 1 && q == 221 {
					t.Fatal("output", q, items)
				}
				recipe := int32(315)
				if q == 221 {
					recipe = 314
				}
				if _, err := s.recipeDebits(s.game.recipes[recipe]); err == nil {
					t.Fatal("replayed craft")
				}
			}
			s.maestroAccepted = stage == 101
			d := s.smithObjective(q, dwarfCond(q, stage), 40)
			if len(d.mobs) > 0 {
				d.npc = d.mobs[0]
				d.commands = []string{"kill"}
			}
			if d.npc == 0 {
				t.Fatal("no step", q, stage, items)
			}
			for _, a := range d.commands {
				if a == "Script" {
					a = "talk"
				} else if a != "kill" {
					a = strings.Fields(a)[2]
				}
				x := dwarfStep{class: 56, level: 40, q: q, n: d.npc, stage: stage, action: a, items: items, delta: map[int32]int32{}, first: true, roll: func(int) int { return 0 }}
				x.resolve()
				if x.stage == -1 {
					if x.xp != []int64{80993, 12969, 46000}[i] || x.sp != []int32{12250, 1000, 5900}[i] {
						t.Fatal("reward", q, x.xp, x.sp)
					}
					x.cleanup()
				}
				stage = x.stage
				for id, n := range x.delta {
					items[id] += n
					if items[id] < 0 {
						t.Fatal("overdraw", q, id)
					}
				}
			}
		}
		s.journal[q] = stage
		if q == 216 && items[1458] != 10+saved {
			t.Fatal("key reserve", items[1458])
		}
		if stage != -1 || items[warsmithPath.proofs[i]] != 1 {
			t.Fatal("unfinished", q, stage, items)
		}
	}
	if items[1458] != saved {
		t.Fatal("crystal balance after key", items[1458], saved)
	}
	if spentMP != 800 || crystals != 80 || fees != 7000 || skins != 100 || len(s.botBook) != 2 || items[7562] != 158 {
		t.Fatal(spentMP, crystals, fees, skins, s.botBook, items)
	}
	for _, id := range []int32{57, 1867, 3023, 3024, 3030, 3139, 3134, 3138, 3273, 3274, 3275} {
		if items[id] != 0 {
			t.Fatal("unexpected balance", id, items[id])
		}
	}
}

func TestSmithKeyHandIn(t *testing.T) {
	items := map[int32]int32{3030: 2, 3272: 2, 3023: 2, 3273: 21, 3274: 11, 3275: 11}
	x := dwarfStep{q: 221, n: 30622, stage: 8, action: "30622-04.htm", items: items, delta: map[int32]int32{}}
	x.resolve()
	if x.stage != 9 || x.delta[3245] != 1 {
		t.Fatal(x)
	}
	for id, v := range items {
		if v+x.delta[id] != 1 {
			t.Fatal("excess debit", id, x.delta)
		}
	}
	x.delta = map[int32]int32{}
	x.resolve()
	if len(x.delta) != 0 {
		t.Fatal("replayed key", x)
	}
	x.stage = 8
	delete(items, 3030)
	x.resolve()
	if x.stage != 8 || len(x.delta) != 0 {
		t.Fatal("missing key", x)
	}
}

func TestSmithShortages(t *testing.T) {
	s := qaArtisanFixture(t)
	s.mp = 100
	s.journal[221] = 8
	r := s.game.recipes[314]
	for _, v := range append([]craftItem{{r.Scroll, 1}}, r.Materials...) {
		s.bags[1] = append(s.bags[1], held{InterludeItem: storage.InterludeItem{CharacterID: 1, ObjectID: v.ID, ItemID: v.ID, Quantity: v.Count, EquippedSlot: -1}})
	}
	scroll := s.findItem(r.Scroll)
	if !r.canRegister(nil, s.craftLimit(), scroll) || r.canRegister(nil, 0, scroll) {
		t.Fatal("book capacity")
	}
	scroll.EquippedSlot = 0
	if order, _ := s.smithOrder(); order.ID != 0 {
		t.Fatal("missing scroll")
	}
	scroll.EquippedSlot = -1
	for _, v := range r.Materials {
		h := s.findItem(v.ID)
		h.Quantity--
		order, _ := s.smithOrder()
		debits, err := s.recipeDebits(r)
		if order.ID != 0 || err != errRefused || len(debits) > 0 || h.Quantity != v.Count-1 || s.mp != 100 || scroll.Quantity != 1 {
			t.Fatal("partial payment", v, order, debits, err)
		}
		h.Quantity++
	}
	if order, h := s.smithOrder(); order.ID != 314 || h != scroll {
		t.Fatal("restocked", order)
	}
	for _, x := range []dwarfStep{
		{q: 216, stage: 0, level: 35, action: "30103-06.htm", items: map[int32]int32{57: 1999}},
		{q: 221, stage: 1, n: 30534, action: "30534-03a.htm", items: map[int32]int32{3263: 1, 57: 4999}},
		{q: 221, stage: 1, n: 30553, action: "talk", items: map[int32]int32{3246: 1, 3255: 1, 1867: 99}},
	} {
		stage := x.stage
		x.delta = map[int32]int32{}
		x.resolve()
		if stage != x.stage || x.delta[57] != 0 || x.delta[1867] != 0 || x.delta[3254] != 0 || x.delta[3260] != 0 {
			t.Fatal("insufficient quest resources", x)
		}
	}
}

func TestBotAlternatives(t *testing.T) {
	for _, c := range []int32{10, 18, 31} {
		s := play{selected: &storage.InterludeCharacter{ClassID: c}, user: "w1_starter_4"}
		if s.alternate(c) {
			t.Fatal(c)
		}
		s.user = "w1_starter_9"
		if !s.alternate(c) {
			t.Fatal(c)
		}
	}
	for _, grade := range []struct {
		name  string
		level int32
	}{{"D", 20}, {"C", 40}, {"B", 52}, {"A", 61}, {"S", 76}} {
		if wearableGrade(grade.name, grade.level-1) || !wearableGrade(grade.name, grade.level) {
			t.Fatal(grade.name)
		}
	}
}
