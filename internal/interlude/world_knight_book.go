package interlude

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Keep already actionable lessons ahead of optional spending. Check again
// at the counter, since both the available SP and inventory can change.
func (s *play) missingDrainBook(now time.Time) skillLearn {
	if !s.worldBot || s.qaPilot || s.localMapBot || s.activeSlot != 0 || s.game.server.ID != 1 ||
		!strings.HasPrefix(s.user, "w1_starter_") || s.bartzKit() || !s.stockReady(now) ||
		s.selected.ClassID != 4 || s.count(1097) != 0 || s.qaSavingForTrial() || s.nextLesson().ID != 0 {
		return skillLearn{}
	}
	for _, v := range s.available() {
		if v.ID == 70 && v.Level == 1 && v.Required == 20 && v.NPC && !v.Auto && v.Cost > 0 && v.Cost <= s.selected.Sp &&
			qaKnightSpell(4, v) && !v.Def.disabled && v.Def.ID == 70 && v.Def.DisplayLevel == 1 &&
			v.Def.Attack != nil && v.Def.Attack.drain > 0 {
			return v
		}
	}
	return skillLearn{}
}

func (s *play) drainTeacher(n *npc, field point) bool {
	return n != nil && distance3(field, n.location()) <= 12000 && slices.Contains(s.game.teachers[n.data.ID], int32(4)) &&
		hasBypass(n.data.pages[0], "npc_%objectId%_SkillList")
}

// Use the same reserves as gear purchases even with KIT disabled. Book
// runs use only a direct walk or free gates, never a paid connection.
func (s *play) knightBookTrip(m *courseMap, now time.Time) courseStep {
	lesson := s.missingDrainBook(now)
	if lesson.ID == 0 {
		return courseStep{}
	}
	field := position(s.selected)
	teacher := m.find(s, courseStep{lesson: lesson}, now)
	if !s.drainTeacher(teacher, field) {
		return courseStep{}
	}
	budget := min(s.stockBudget(), s.kitBudget())
	var best qaOutfit
	var distance float64
	for _, v := range m.books {
		if v.id != 1097 {
			continue
		}
		d := distance3(field, v.vendor.location())
		if d > 12000 {
			continue
		}
		v.price = s.drainBookPrice(v.vendor, v.list)
		if v.price <= 0 || v.price > budget || best.vendor != nil && (v.price > best.price || v.price == best.price && (d > distance || d == distance && !v.before(best))) {
			continue
		}
		best, distance = v, d
	}
	run := s.saleRoute(m, best.vendor, now)
	if run == nil {
		return courseStep{}
	}
	best.count = 1
	run.bookTeacher, run.budget, run.cart[0] = teacher, budget, best.offer
	if !s.fitsStock(run.cart) {
		return courseStep{}
	}
	return courseStep{npc: best.vendor.data.ID, list: best.list, buy: best.offer, restock: run}
}

func (s *play) drainBookPrice(n *npc, list int32) int32 {
	if n.data.Type != "Merchant" || !slices.Contains(s.game.shops[list].NPCs, n.data.ID) ||
		!hasBypass(n.data.pages[0], fmt.Sprintf("npc_%%objectId%%_Buy %d", list)) {
		return 0
	}
	for _, v := range s.game.buyOffers(n, list) {
		if v.id == 1097 {
			return v.price
		}
	}
	return 0
}

func (s *play) knightBookOrder(n *npc, step courseStep, now time.Time) bool {
	v, run := step.buy, step.restock
	return run != nil && run.vendor == n && v.id == 1097 && v.count == 1 && v.price > 0 &&
		run.cart == [2]offer{v} && run.out.fare == 0 && run.back.fare == 0 &&
		s.missingDrainBook(now).ID == 70 && s.drainTeacher(run.bookTeacher, run.field) &&
		v.price <= min(run.budget, s.stockBudget(), s.kitBudget()) && s.fitsStock(run.cart) &&
		v.price == s.drainBookPrice(n, step.list)
}
