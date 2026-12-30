package interlude

import (
	"slices"
	"time"
)

// Replenish one batch for the current weapon only when all inputs are
// already owned. Never redirect a trial or gear hunt to gather supplies.
func (s *play) qaShotOrder() (craftRecipe, *held) {
	if !s.qaPilot || !s.worldBot || !s.ownsCharacter() || s.game.server.ID != 1 || s.selected.ClassID != 57 || s.game.trialRecipesOnly {
		return craftRecipe{}, nil
	}
	if s.qaSavingForTrial() || s.shots.loaded[1] != 0 || s.auto != nil || len(s.pending) > 0 || s.fishingSession != nil || time.Now().Before(s.ready) {
		return craftRecipe{}, nil
	}
	if lv := s.base().level; lv < 40 || lv >= 50 {
		return craftRecipe{}, nil
	}
	p := s.shotPouch()
	if p.kind != 1 || p.stock >= p.cost || s.usableCharge(p.preferred, 1) != p.cost {
		return craftRecipe{}, nil
	}
	var id int32
	switch p.preferred {
	case 1463:
		id = 20
	case 1464:
		id = 21
	default:
		return craftRecipe{}, nil
	}
	r := s.game.recipes[id]
	if r.ID != id || r.Output.ID != p.preferred || r.Level > s.craftRank() || s.mp < r.Cost.MP {
		return craftRecipe{}, nil
	}
	var scroll *held
	preview := r
	if !slices.Contains(s.botBook, id) {
		scroll = s.findItem(r.Scroll)
		if s.game.scrolls[r.Scroll] != id || !r.canRegister(s.botBook, s.craftLimit(), scroll) {
			return craftRecipe{}, nil
		}
		// Registration frees its own weight and possibly one slot. Only the
		// preview includes the scroll. The craft action pays the original recipe.
		preview.Materials = slices.Concat(r.Materials, []craftItem{{r.Scroll, 1}})
	}
	if _, err := s.recipeDebits(preview); err != nil {
		return craftRecipe{}, nil
	}
	return r, scroll
}
