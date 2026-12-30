package interlude

import (
	"slices"
	"time"
)

// Replenish one batch for the current weapon only when all inputs are
// already owned. Never redirect a trial or gear hunt to gather supplies.
func (s *play) qaShotOrder() (craftRecipe, *held) {
	r, scroll, ore := s.qaShotPlan()
	if ore != 0 {
		return craftRecipe{}, nil
	}
	return r, scroll
}

// Return the missing Soul Ore only if all other prerequisites are met.
// Verify the eventual batch load separately from the shop's carry limit.
func (s *play) qaShotPlan() (craftRecipe, *held, int32) {
	if !s.qaPilot || !s.worldBot || !s.ownsCharacter() || s.game.server.ID != 1 || s.selected.ClassID != 57 || s.game.trialRecipesOnly {
		return craftRecipe{}, nil, 0
	}
	if s.qaSavingForTrial() || s.shots.loaded[1] != 0 || s.auto != nil || len(s.pending) > 0 || s.fishingSession != nil || time.Now().Before(s.ready) {
		return craftRecipe{}, nil, 0
	}
	if lv := s.base().level; lv < 40 || lv >= 50 {
		return craftRecipe{}, nil, 0
	}
	p := s.shotPouch()
	if p.kind != 1 || p.stock >= p.cost || s.usableCharge(p.preferred, 1) != p.cost {
		return craftRecipe{}, nil, 0
	}
	var id int32
	switch p.preferred {
	case 1463:
		id = 20
	case 1464:
		id = 21
	default:
		return craftRecipe{}, nil, 0
	}
	r := s.game.recipes[id]
	if r.ID != id || r.Output.ID != p.preferred || r.Level > s.craftRank() || s.mp < r.Cost.MP {
		return craftRecipe{}, nil, 0
	}
	var scroll *held
	preview := r
	preview.Materials = slices.Clone(r.Materials)
	var ore int32
	for i, m := range preview.Materials {
		if m.ID == 1785 {
			ore = max(0, m.Count-s.count(1785))
			preview.Materials[i].Count -= ore
		}
	}
	if !slices.Contains(s.botBook, id) {
		scroll = s.findItem(r.Scroll)
		if s.game.scrolls[r.Scroll] != id || !r.canRegister(s.botBook, s.craftLimit(), scroll) {
			return craftRecipe{}, nil, 0
		}
		// Registration frees its own weight and possibly one slot. Only the
		// preview includes the scroll. The craft action pays the original recipe.
		preview.Materials = append(preview.Materials, craftItem{r.Scroll, 1})
	}
	if _, err := s.recipeDebits(preview); err != nil {
		return craftRecipe{}, nil, 0
	}
	return r, scroll, ore
}

func (s *play) qaOreOrder(n *npc, step courseStep) bool {
	v, run := step.buy, step.restock
	if run == nil || n == nil || n.data == nil || run.vendor != n || step.npc != n.data.ID || s.visible[n.id] != n || s.merchant != n.id || s.selling || s.shop != step.list || run.out.fare != 0 || run.back.fare != 0 {
		return false
	}
	_, _, ore := s.qaShotPlan()
	return ore > 0 && v.id == 1785 && v.count == ore && v.price > 0 && v.price <= min(run.budget, s.supplyBudget(true))/ore && run.cart == [2]offer{v} && s.fitsStock(run.cart) && s.qaLocalOffer(townStore{n, step.list}, 1785, ore) == v
}
