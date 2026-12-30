package interlude

import (
	"context"
	"slices"
	"time"

	"l2solo/internal/storage"
)

// Provenance is deliberately session-local. A bag reload cannot turn an
// old possession into loot from a dedicated solo gathering trip.
type qaCrystalRun struct {
	source, item, alternate int32
	drop                    *pile
	receipt                 storage.InterludeItem
	using, keyRecovery      bool
}

func (s *play) qaArtisan() bool {
	r := qaPaths[4]
	return s.qaPilot && s.worldBot && !s.localMapBot && s.game.server.ID == 1 && s.user == r.login && s.ownsCharacter() && s.selected.Name == r.name && s.selected.ClassID == r.first && s.activeSlot == 0 && s.actor.roster() == nil
}

func (s *play) qaCrystalNeed() int32 {
	if !s.qaArtisan() || !s.game.report.Warsmith || s.game.dwarves == nil || s.craftRank() < 1 || s.base().level < 35 {
		return 0
	}
	if !slices.ContainsFunc(s.learned, func(d skillDefinition) bool {
		return d.ID == 248 && d.DisplayLevel == 1 && d.Mode == "P" && !d.disabled
	}) {
		return 0
	}
	r := s.finalRecipe()
	if (r.ID != 315 && r.ID != 314) || s.missing(r) != 1458 {
		return 0
	}
	// Ambiguous stacks are not an authorization to destroy an item.
	seen := false
	for _, h := range s.bag() {
		if h.ItemID == 1458 {
			if seen || h.Quantity <= 0 || h.EquippedSlot >= 0 || h.CharacterID != s.actor.id {
				return 0
			}
			seen = true
		}
	}
	// 315 consumes ten per ring. Reserve ten more for 314, unless the
	// key or its trial has already been completed.
	var total int32
	if r.ID == 315 {
		total = 10 * (7 - s.count(3139))
	}
	if s.count(3030) == 0 && s.count(3238) == 0 && s.journal[221] >= 0 && s.journal[221] <= 8 {
		total += 10
	}
	return max(0, total-s.count(1458))
}

// Only after handing in the rings may a short Titan Key order use one
// indivisible Ring of Devotion. The real deficit stays unchanged for QA
// progress. The ordinary crystal transaction keeps the entire 32-D yield.
func (s *play) qaCrystalBatch() int32 {
	need := s.qaCrystalNeed()
	if need < 1 || need > 10 || s.journal[216] != -1 || s.journal[221] != 8 {
		return need
	}
	if s.base().level < 38 || s.count(3119) != 1 || s.count(3272) != 1 || s.game.defs[890].price != 18000 {
		return 0
	}
	r := s.game.recipes[314]
	if !slices.Contains(s.botBook, r.ID) && !r.canRegister(s.botBook, s.craftLimit(), s.findItem(r.Scroll)) {
		return 0
	}
	return 32
}

// RequestCrystallizeItem always converts the whole instance. With a
// ceiling of 80, at most two of these low-price drops can ever fit.
func qaCrystalPart(need, yield int32) bool {
	if need > 80 || yield != 32 && yield != 38 && yield != 48 {
		return false
	}
	switch need - yield {
	case 0, 32, 38, 48:
		return true
	}
	return false
}

var qaCrystalSources = [...]struct{ id, yield int32 }{{847, 48}, {890, 32}, {604, 38}, {40, 38}}

func (s *play) qaCrystalSource(m *courseMap, need, item, yield int32) bool {
	if !qaCrystalPart(need, yield) || m.ingredients[item] {
		return false
	}
	h := held{InterludeItem: storage.InterludeItem{ItemID: item, Quantity: 1}, def: s.game.defs[item]}
	return h.def.crystalBase == yield && qaCrystalTemplate(h)
}

func (s *play) qaCrystalHunt(m *courseMap) courseStep {
	need := s.qaCrystalBatch()
	if need == 0 {
		return courseStep{}
	}
	// Spoil grants are not solo ground drops and carry no pickup receipt.
	sources := courseMap{drops: m.drops, byID: m.byID}
	var plans [len(qaCrystalSources)]courseStep
	for i, v := range qaCrystalSources {
		if !s.qaCrystalSource(m, need, v.id, v.yield) {
			continue
		}
		plans[i] = s.gather(&sources, v.id)
		plans[i].crystal = v.id
	}
	for i, step := range plans {
		if len(step.mobs) == 0 {
			continue
		}
		left := need - qaCrystalSources[i].yield
		for j, other := range plans {
			if left == 0 || left == qaCrystalSources[j].yield && len(other.mobs) > 0 {
				return step
			}
		}
	}
	return courseStep{}
}

// A single drop group can advertise both wanted items. Bind the second
// template only if the selected monster actually drops it.
func (s *play) qaCrystalTarget(m *courseMap, n *npc, item int32) qaCrystalRun {
	need := s.qaCrystalBatch()
	run := qaCrystalRun{source: n.id, item: item, keyRecovery: s.journal[216] == -1 && s.journal[221] == 8}
	if run.keyRecovery && (need != 32 || item != 890 || !slices.Contains(m.drops[item], n.data.ID) || !s.qaCrystalSource(m, need, item, 32)) {
		return qaCrystalRun{}
	}
	for _, v := range qaCrystalSources {
		if v.id != item && slices.Contains(m.drops[v.id], n.data.ID) && s.qaCrystalSource(m, need, v.id, v.yield) {
			run.alternate = v.id
			break
		}
	}
	return run
}

func (s *play) qaMarkDrop(drops []*pile) {
	q := &s.qaCrystal
	if q.source == 0 || q.drop != nil || q.receipt.ObjectID != 0 || s.qaCrystalNeed() == 0 {
		return
	}
	for _, v := range drops {
		if v.source == q.source && (v.item == q.item || v.item == q.alternate) && v.owner == s.actor.id && v.saved && v.token != "" && v.count == 1 && !v.raidDrop {
			q.item, q.drop = v.item, v
			break
		}
	}
	q.source = 0
}

func (s *play) qaReceiveDrop(v *pile, row storage.InterludeItem) {
	q := &s.qaCrystal
	if v == nil || q.drop != v {
		return
	}
	q.drop = nil
	if s.qaArtisan() && row.ObjectID > 0 && row.CharacterID == s.actor.id && row.ItemID == v.item && row.Quantity == 1 && row.EquippedSlot == -1 && row.EnchantLevel == 0 {
		q.receipt = row
	}
}

func qaCrystalTemplate(h held) bool {
	d := h.def
	id, n, rank := h.crystalYield()
	if id != 1458 || rank != 1 || d.noSale || d.noTrade || d.noDrop || d.handler != "" || d.temporary || d.price <= 0 || d.price > 26900 || d.petRestricted || d.petSpecies != "" || d.etcType != "" {
		return false
	}
	switch h.ItemID {
	case 847:
		return d.category == 2 && n == 48 && d.slot == 1 && d.mask == 6 && d.stats["mDef"] > 0
	case 890:
		return d.category == 2 && n == 32 && d.slot == 4 && d.mask == 48 && d.stats["mDef"] > 0
	case 604:
		return d.category == 1 && n == 38 && d.slot == 9 && d.mask == 512 && d.stats["pDef"] == 19
	case 40:
		return d.category == 1 && n == 38 && d.slot == 12 && d.mask == 4096 && d.stats["pDef"] == 19
	}
	return false
}

func (s *play) qaSpareCrystal(h *held) bool {
	if h == nil || h.InterludeItem != s.qaCrystal.receipt || h.ObjectID <= 0 || h.EquippedSlot != -1 || h.EnchantLevel != 0 || h.Quantity != 1 || !s.qaArtisan() || h.CharacterID != s.actor.id {
		return false
	}
	d := h.def
	keyRecovery := s.journal[216] == -1 && s.journal[221] == 8
	if s.qaCrystal.keyRecovery != keyRecovery || keyRecovery && (h.ItemID != 890 || d.price != 18000) {
		return false
	}
	if !qaCrystalTemplate(*h) || !qaCrystalPart(s.qaCrystalBatch(), d.crystalBase) {
		return false
	}
	if d.category == 1 {
		// Boots and gloves require a strictly stronger piece already worn.
		for _, other := range s.bag() {
			if other.EquippedSlot == d.slot && other.ObjectID != h.ObjectID && other.CharacterID == h.CharacterID && other.def.category == 1 && other.def.mask == d.mask && !other.def.temporary && other.def.stats["pDef"] > d.stats["pDef"] {
				return true
			}
		}
		return false
	}
	var slots [2]bool
	for _, other := range s.bag() {
		i := other.EquippedSlot - d.slot
		if i >= 0 && i < 2 && other.ObjectID != h.ObjectID && other.CharacterID == h.CharacterID && other.def.mask == d.mask && other.def.stats["mDef"] >= d.stats["mDef"] {
			slots[i] = true
		}
	}
	return slots[0] && slots[1]
}

func (s *play) qaCrystallize(now time.Time) error {
	q := &s.qaCrystal
	if q.receipt.ObjectID == 0 || now.Before(s.crystalReady) || !s.shopIdle() {
		return nil
	}
	defer func() { *q = qaCrystalRun{} }()
	if !s.qaSpareCrystal(s.marketItem(q.receipt.ObjectID, 1, 0x72)) {
		return nil
	}
	q.using = true
	return s.process(s.ctx, packet{0x72}.ints(q.receipt.ObjectID, 1))
}

// Called under the same character and inventory locks as the debit.
func (s *play) qaCrystalStage(ctx context.Context, q *storage.Queries) error {
	rows, err := q.CharacterQuests(ctx, storage.CharacterQuestsParams{OwnerName: s.user, ObjectID: s.selected.ObjectID})
	if err != nil {
		return err
	}
	var live journal
	for _, row := range rows {
		if row.QuestID == 216 || row.QuestID == 221 {
			live[row.QuestID] = dwarfCond(row.QuestID, row.Stage)
		}
	}
	if live[216] != s.journal[216] || live[221] != s.journal[221] {
		return errRefused
	}
	return nil
}
