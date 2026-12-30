package interlude

import (
	"testing"
	"time"

	"l2solo/internal/storage"
)

func qaArtisanFixture(t *testing.T) *play {
	t.Helper()
	s := qaMidHunter(t, qaPaths[4])
	s.selected.Name, s.selected.Xp = qaPaths[4].name, 3600
	s.game.careers = &careerPack{}
	s.game.dwarves = &dwarfPack{}
	s.game.report.Warsmith = true
	s.game.teachers = map[int32][]int32{30527: {56}}
	tpl := s.game.classes[56]
	lesson := skillDefinition{ID: 248, DisplayLevel: 1, Mode: "P"}
	tpl.training = []skillLearn{{ID: 248, Level: 1, NPC: true, Required: 20, Cost: 3700, Def: lesson}}
	s.game.classes[56] = tpl
	s.learned = []skillDefinition{{ID: 172, DisplayLevel: 1}, lesson}
	trialRecipeFixture(&s.game.gamePack)
	s.game.defs[1458] = itemDef{stackable: true}
	s.game.defs[847] = itemDef{slot: 1, mask: 6, price: 26900, category: 2, grade: "D", crystalBase: 48, stats: map[string]int32{"mDef": 24}}
	s.game.defs[890] = itemDef{slot: 4, mask: 48, price: 18000, category: 2, grade: "D", crystalBase: 32, stats: map[string]int32{"mDef": 16}}
	return s
}

func qaSmithFixture(t *testing.T) *play {
	s := qaArtisanFixture(t)
	s.journal[216] = 6
	s.botBook = []int32{315}
	s.bags[1] = append(s.bags[1], held{InterludeItem: storage.InterludeItem{CharacterID: 1, ObjectID: 3122, ItemID: 3122, Quantity: 1, EquippedSlot: -1}})
	for _, id := range []int32{3138, 3134} {
		s.bags[1] = append(s.bags[1], held{InterludeItem: storage.InterludeItem{CharacterID: 1, ObjectID: id, ItemID: id, Quantity: 7, EquippedSlot: -1}})
	}
	return s
}

func TestQACrystalLesson(t *testing.T) {
	s := qaSmithFixture(t)
	s.learned = s.learned[:1]
	for _, tc := range []struct {
		xp       int64
		sp, want int32
		qa       bool
	}{{1900, 3700, 0, true}, {2000, 3699, 0, true}, {2000, 3700, 0, false}, {2000, 3700, 248, true}} {
		s.selected.Xp, s.selected.Sp, s.qaPilot = tc.xp, tc.sp, tc.qa
		if got := s.nextLesson(); got.ID != tc.want {
			t.Fatal(tc, got)
		}
	}
	s.learned = append(s.learned, s.game.classes[56].training[0].Def)
	if s.nextLesson().ID != 0 {
		t.Fatal("duplicate lesson")
	}
}

func TestQACrystalOrigin(t *testing.T) {
	s := qaSmithFixture(t)
	n := &npc{id: 71, data: &npcData{ID: 20228, Level: 28, Type: "Monster"}}
	n.data.Reward.XP = 10
	m := &courseMap{populationSecond: true, drops: map[int32][]int32{847: {20228}, 890: {20228}}, byID: map[int32][]*npc{20228: {n}}}
	if step := s.supplyStep(m, time.Now()); step.crystal != 847 || len(step.mobs) != 1 || step.mobs[0] != 20228 {
		t.Fatal(step)
	}
	for i, id := range []int32{847, 890} {
		d := s.game.defs[id]
		for slot := d.slot; slot <= d.slot+1; slot++ {
			s.bags[1] = append(s.bags[1], held{storage.InterludeItem{CharacterID: 1, ObjectID: 100 + slot, ItemID: id, Quantity: 1, EquippedSlot: slot}, d})
		}
		row := storage.InterludeItem{CharacterID: 1, ObjectID: id, ItemID: id, Quantity: 1, EquippedSlot: -1}
		s.bags[1] = append(s.bags[1], held{row, d})
		h := s.findItem(id)
		if s.qaSpareCrystal(h) {
			t.Fatal("untracked inventory")
		}
		drop := &pile{source: 71, owner: 1, item: id, count: 1, saved: true, token: "committed"}
		s.qaCrystal = s.qaCrystalTarget(m, n, id)
		s.qaMarkDrop([]*pile{drop})
		other := *drop
		s.qaReceiveDrop(&other, row)
		if s.qaSpareCrystal(h) {
			t.Fatal("wrong pickup")
		}
		s.qaReceiveDrop(drop, row)
		if !s.qaSpareCrystal(h) {
			t.Fatal("missing spare", i, s.qaCrystalNeed())
		}
		for _, change := range []func(*held){
			func(v *held) { v.EquippedSlot = d.slot },
			func(v *held) { v.EnchantLevel = 1 },
			func(v *held) { v.CharacterID = 2 },
			func(v *held) { v.def.category = 3 },
			func(v *held) { v.def.price = 50000 },
			func(v *held) { v.def.noDestroy = true },
			func(v *held) { v.ObjectID++ },
		} {
			v := *h
			change(&v)
			if s.qaSpareCrystal(&v) {
				t.Fatal("unsafe item", v)
			}
		}
		worn := &s.bag()[len(s.bag())-2]
		worn.EquippedSlot = -1
		if s.qaSpareCrystal(h) {
			t.Fatal("empty paired slot")
		}
		worn.EquippedSlot = d.slot + 1
		s.qaPilot = false
		if s.qaSpareCrystal(h) {
			t.Fatal("ordinary bot")
		}
		s.qaPilot = true
		s.journal[216] = 0
		if s.qaSpareCrystal(h) {
			t.Fatal("cancelled quest")
		}
		s.journal[216] = 6
		s.qaCrystal = qaCrystalRun{}
		if s.qaSpareCrystal(h) {
			t.Fatal("relogin reused provenance")
		}
		if i == 0 {
			// Four rings already committed, leaving eight crystals.
			for id, count := range map[int32]int32{3139: 4, 1458: 8} {
				s.bags[1] = append(s.bags[1], held{InterludeItem: storage.InterludeItem{CharacterID: 1, ObjectID: id, ItemID: id, Quantity: count, EquippedSlot: -1}})
			}
			if s.qaCrystalNeed() != 32 || s.qaCrystalHunt(m).crystal != 890 {
				t.Fatal("resume")
			}
		}
	}
	s.findItem(1458).Quantity = 40
	if s.qaCrystalNeed() != 0 || s.qaCrystalHunt(m).crystal != 0 {
		t.Fatal("exceeded 80")
	}
}

func TestQACrystalRecovery(t *testing.T) {
	s := qaSmithFixture(t)
	s.journal[216], s.journal[221] = -1, 8
	s.botBook = []int32{314}
	s.game.recipes[314] = craftRecipe{ID: 314, Level: 1, Scroll: 3023, Materials: []craftItem{{1458, 10}}, Output: craftItem{3030, 1}}
	if s.qaCrystalNeed() != 10 || s.qaCrystalHunt(&courseMap{}).crystal != 0 {
		t.Fatal("incomplete trial state cannot authorize a spare")
	}
	s.bags[1] = append(s.bags[1], held{InterludeItem: storage.InterludeItem{CharacterID: 1, ObjectID: 3, ItemID: 1458, Quantity: 10, EquippedSlot: -1}})
	if s.qaCrystalNeed() != 0 || s.missing(s.finalRecipe()) != 0 {
		t.Fatal("reserved key materials")
	}
	before := qaObjective(221, 8, s.count)
	s.findItem(1458).Quantity = 0
	s.bags[1] = append(s.bags[1], held{InterludeItem: storage.InterludeItem{CharacterID: 1, ObjectID: 4, ItemID: 3030, Quantity: 1, EquippedSlot: -1}})
	if !qaObjective(221, 8, s.count).advances(before) || s.finalRecipe().ID != 0 {
		t.Fatal("key repeated")
	}
}
