package interlude

import (
	"context"
	"slices"

	"l2solo/internal/storage"
)

// A C recipe can be registered before collecting its first crystal.
// The normal item handler still checks the learned skill and pays the scroll.
func (s *play) qaCRecipe() craftRecipe {
	if !s.qaWarsmith() || s.botBook == nil || s.game.trialRecipesOnly || s.qaSavingForTrial() || s.shots.loaded[1] != 0 || s.count(1459) != 0 {
		return craftRecipe{}
	}
	if !slices.ContainsFunc(s.learned, func(d skillDefinition) bool {
		return d.ID == 248 && d.Mode == "P" && d.DisplayLevel == 2 && !d.disabled
	}) {
		return craftRecipe{}
	}
	p := s.shotPouch()
	if p.preferred != 1464 || p.stock >= p.cost {
		return craftRecipe{}
	}
	r := s.qaPouchRecipe(p)
	if r.ID != 21 || r.Scroll != 1805 || s.game.scrolls[r.Scroll] != 21 || r.Level != 4 || r.Chance != 100 || r.Cost.MP != 70 || r.Output.Count != 476 || !slices.Equal(r.Materials, []craftItem{{1785, 15}, {1459, 1}}) {
		return craftRecipe{}
	}
	return r
}

func (s *play) qaCScroll() *held {
	r := s.qaCRecipe()
	if r.ID == 0 || !s.shopIdle() {
		return nil
	}
	scroll := s.findItem(r.Scroll)
	if !r.canRegister(s.botBook, s.craftLimit(), scroll) {
		return nil
	}
	return scroll
}

// Only the unenchanted Aquastone Ring from the 0.1.27 template is in
// scope. Both permanent ring slots must already be at least as good.
func (s *play) qaCSpare() bool {
	if !slices.Contains(s.botBook, int32(21)) || s.qaCRecipe().ID != 21 || !s.game.defs[1459].stackable {
		return false
	}
	d := s.game.defs[883]
	ring := held{InterludeItem: storage.InterludeItem{ItemID: 883, Quantity: 1}, def: d}
	id, yield, rank := ring.crystalYield()
	if id != 1459 || yield != 41 || rank != 2 || d.slot != 4 || d.mask != 48 || d.category != 2 || d.stats["mDef"] != 26 || d.price != 103000 || d.noSale || d.noTrade || d.noDrop || d.handler != "" || d.etcType != "" || d.petRestricted || d.petSpecies != "" {
		return false
	}
	var worn [2]int32
	for _, h := range s.bag() {
		if h.ItemID == 1459 {
			return false
		}
		if h.EquippedSlot != 4 && h.EquippedSlot != 5 {
			continue
		}
		i := h.EquippedSlot - 4
		if worn[i] != 0 || h.ObjectID <= 0 || h.CharacterID != s.actor.id || h.Quantity != 1 || h.def.temporary || h.def.category != 2 || h.def.mask != 48 || h.def.stats["mDef"] < 26 {
			return false
		}
		worn[i] = h.ObjectID
	}
	return worn[0] > 0 && worn[1] > 0 && worn[0] != worn[1]
}

func (s *play) qaLockCRecipe(ctx context.Context, q *storage.Queries) error {
	if !s.qaCSpare() {
		return errRefused
	}
	_, err := q.LockWorkshopRecipe(ctx, storage.LockWorkshopRecipeParams{CharacterID: s.actor.id, RecipeID: 21, MinRank: 4})
	return err
}
