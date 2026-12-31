package interlude

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"math"
	"testing"
	"time"
)

func depotTemplates(g *Game) {
	smith := g.classes[0]
	smith.class, smith.race, smith.maxLoad = 57, 4, 10000
	smith.training = []skillLearn{{ID: 172, Level: 1, Required: 1, Def: skillDefinition{ID: 172, DisplayLevel: 1}}}
	g.classes[57] = smith
	g.kits = map[int32]json.RawMessage{57: json.RawMessage("[]")}
	g.defs = itemDefs{57: {slot: -1, stackable: true}, 1: {slot: -1}}
	g.recipes = map[int32]craftRecipe{}
	g.scrolls = map[int32]int32{}
	for i := int32(1); i <= 7; i++ {
		id := 6200 + i
		g.defs[id] = itemDef{slot: -1, stackable: true}
		g.scrolls[id] = i
		g.recipes[i] = craftRecipe{ID: i, Scroll: id, Kind: "dwarven", Level: max(1, i-1), Chance: 100, Output: craftItem{1, 1}}
	}
}

func depotFixture(t *testing.T) (*worldTrio, *play) {
	t.Helper()
	w, s, _ := peerGearWorld(t)
	depotTemplates(w.g)
	s.selected.ClassID = 57
	s.learned = []skillDefinition{{ID: 172, DisplayLevel: 1}}
	s.health = s.base().hp
	items := bag{peerPiece(s, 57, 1, 50000)}
	for i := int32(1); i <= 7; i++ {
		items = append(items, peerPiece(s, 6200+i, i+1, 3))
	}
	for i := int32(9); i <= 99; i++ {
		items = append(items, peerPiece(s, 1, i, 1))
	}
	s.bags[s.actor.id] = items
	return w, s
}

func TestBartzRecipeDepotPlan(t *testing.T) {
	_, s := depotFixture(t)
	book := map[int32]bool{7: true}
	from, to, err := s.depotPlan(nil, book)
	if err != nil || len(to) != 5 || to[0].ItemID != 6207 || to[0].Quantity != 3 || from[0].Quantity != 49850 ||
		from[1].Quantity != 3 || from[2].Quantity != 3 || s.count(57) != 50000 || s.count(6207) != 3 {
		t.Fatal(err, to)
	}
	for i := int32(10); len(book) < s.craftLimit(); i++ {
		book[i] = true
	}
	_, to, err = s.depotPlan(nil, book)
	if err != nil || to[1].ItemID != 6201 {
		t.Fatal(err, to)
	}
	var expanded skillDefinition
	if err := xml.Unmarshal([]byte(`<skill><table name="#power">6</table></skill>`), &expanded); err != nil {
		t.Fatal(err)
	}
	expanded.ID, expanded.DisplayLevel = 1368, 1
	s.learned = append(s.learned, expanded)
	from, _, err = s.depotPlan(nil, book)
	if err != nil || s.craftLimit() != 56 || from[1].Quantity != 3 || from[2].Quantity != 3 {
		t.Fatal("expanded book must protect learnable recipes", err)
	}
	s.bags[s.actor.id] = s.bag()[:98]
	_, to, err = s.depotPlan(nil, book)
	if err != nil || len(to) != 4 {
		t.Fatal(err, len(to))
	}
	s.bags[s.actor.id] = s.bag()[:97]
	if _, _, err = s.depotPlan(nil, book); !errors.Is(err, errRefused) {
		t.Fatal(err)
	}
}

func TestBartzRecipeDepotFull(t *testing.T) {
	_, s := depotFixture(t)
	stored := make(bag, 120)
	for i := range stored {
		stored[i] = peerPiece(s, 1, 1000+int32(i), 1)
	}
	if _, _, err := s.depotPlan(stored, nil); !errors.Is(err, errRefused) {
		t.Fatal(err)
	}
	stored[0] = peerPiece(s, 6204, 1000, math.MaxInt32-2)
	if _, _, err := s.depotPlan(stored, nil); !errors.Is(err, errRefused) {
		t.Fatal(err)
	}
	stored[0].Quantity--
	from, to, err := s.depotPlan(stored, nil)
	if err != nil || len(to) != 120 || to[0].Quantity != math.MaxInt32 || from[0].Quantity != 49970 {
		t.Fatal(err)
	}
}

func TestBartzRecipeDepotScope(t *testing.T) {
	w, s := depotFixture(t)
	p, now := w.parties[0], time.Now()
	t.Setenv("L2SOLO_BARTZ_RECIPE_DEPOT", "")
	if w.depotReady(p, s, now) {
		t.Fatal("enabled by default")
	}
	t.Setenv("L2SOLO_BARTZ_RECIPE_DEPOT", "1")
	if !w.depotReady(p, s, now) {
		t.Fatal("idle smith refused")
	}
	for reason, block := range map[string]func(*worldTrio, *play){
		"world":  func(w *worldTrio, _ *play) { w.g.server.ID = 2 },
		"raid":   func(w *worldTrio, _ *play) { w.parties[0].raid.travel = &bartzTransit{} },
		"combat": func(_ *worldTrio, s *play) { s.woundedUntil = now.Add(time.Minute) },
		"qa":     func(_ *worldTrio, s *play) { s.qaPilot = true },
		"player": func(_ *worldTrio, s *play) { s.worldBot = false },
		"shop":   func(_ *worldTrio, s *play) { s.managing = true },
		"money":  func(_ *worldTrio, s *play) { s.bag()[0].Quantity = bartzFundReserve(s.base().level) + 2499 },
		"skill":  func(_ *worldTrio, s *play) { s.learned = nil },
	} {
		v, b := depotFixture(t)
		block(v, b)
		if v.depotReady(v.parties[0], b, now) {
			t.Fatal(reason)
		}
	}
	n := &npc{id: 71, data: &npcData{Type: "Warehouse"}, point: position(s.selected), hp: 1, maxHP: 1}
	n.x += 140
	s.visible = map[int32]*npc{n.id: n}
	if !s.depotNear(n) {
		t.Fatal("140")
	}
	n.x++
	if s.depotNear(n) {
		t.Fatal("141")
	}
	n.x--
	n.hp = 0
	if s.depotNear(n) {
		t.Fatal("dead")
	}
	n.hp = 1
	delete(s.visible, n.id)
	if s.depotNear(n) {
		t.Fatal("hidden")
	}
}

func TestBartzRecipeDepotGoods(t *testing.T) {
	w, s := depotFixture(t)
	h := s.bag()[1]
	for _, change := range []func(*held){
		func(h *held) { h.CharacterID++ }, func(h *held) { h.EquippedSlot = 0 }, func(h *held) { h.Quantity = 0 }, func(h *held) { h.EnchantLevel = 1 }, func(h *held) { h.ItemID = 1 },
	} {
		x := h
		change(&x)
		if _, ok := s.depotScroll(x); ok {
			t.Fatal(x)
		}
	}
	for _, d := range []itemDef{{stackable: true, temporary: true}, {stackable: true, category: 3}, {stackable: true, etcType: "PET_COLLAR"}} {
		w.g.defs[h.ItemID] = d
		if _, ok := s.depotScroll(h); ok {
			t.Fatal(d)
		}
	}
	w.g.defs[h.ItemID] = h.def
	r := w.g.recipes[1]
	r.Kind = "common"
	w.g.recipes[1] = r
	if _, ok := s.depotScroll(h); ok {
		t.Fatal("common recipe")
	}
}
