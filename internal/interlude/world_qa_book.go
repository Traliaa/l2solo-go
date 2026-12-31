package interlude

import (
	"fmt"
	"slices"
	"time"
)

func qaSpellbook(id int32) bool {
	return id == 1095 || id == 1096 || id == 1097 || id == 1294 || id == 1378
}

// Only the first CT0 rank consumes a book. A promoted character may still
// need the inherited first rank, including Human Knight's Drain Health.
func qaKnightSpell(class int32, v skillLearn) bool {
	var id int32
	switch {
	case (v.ID == 77 || v.ID == 91) && qaStarterLesson(class, v.ID):
		if v.Level > 2 {
			return false
		}
		id = 1294
		if v.ID == 77 {
			id = 1095
		}
	case v.ID == 45 && (class == 4 || class == 5) && v.Level <= 9:
		id = 1378
	case v.ID == 58 && (class == 18 || class == 19 || class == 20):
		id = 1096
	case v.ID == 70 && (class == 4 || class == 5 || class == 31 || class == 32 || class == 33):
		id = 1097
	default:
		return false
	}
	if v.Level != 1 {
		return v.Level > 1 && len(v.Books) == 0
	}
	return len(v.Books) == 1 && v.Books[0].ID == id && v.Books[0].Count == 1
}

func (s *play) qaMissingBooks() []skillLearn {
	if !s.qaPilot || s.selected.Sp <= 0 {
		return nil
	}
	switch s.selected.ClassID {
	case 4, 5, 18, 19, 20, 31, 32, 33:
	default:
		return nil
	}
	var missing []skillLearn
	for _, v := range s.available() {
		if v.Level == 1 && qaKnightSpell(s.selected.ClassID, v) && v.NPC && !v.Auto && v.Cost > 0 && v.Cost <= s.selected.Sp &&
			!v.Def.disabled && v.Def.ID == v.ID && v.Def.DisplayLevel == 1 && s.count(v.Books[0].ID) == 0 && s.qaLessonFits(v) {
			missing = append(missing, v)
		}
	}
	slices.SortFunc(missing, func(a, b skillLearn) int { return int(a.Required) - int(b.Required) })
	return missing
}

func (s *play) qaBookBudget(now time.Time, fare int32) int32 {
	if !s.qaPilot || !s.stockReady(now) || fare < 0 || s.qaSavingForTrial() {
		return 0
	}
	money := max(0, s.count(57)-fare)
	if s.bartzStock() {
		money -= stockReserve(s.base().level)
	}
	return max(0, money)
}

// Use the same local merchant index, floor filter and trip accounting as
// equipment. Never combine Buy and SkillList in one NPC visit.
func (s *play) qaBookTrip(m *courseMap, now time.Time) courseStep {
	if len(m.books) == 0 {
		return courseStep{}
	}
	for _, lesson := range s.qaMissingBooks() {
		if m.find(s, courseStep{lesson: lesson}, now) == nil {
			continue
		}
		if step := s.qaBookOffer(m, lesson.Books[0].ID, now); step.restock != nil {
			return step
		}
	}
	return courseStep{}
}

func (s *play) qaBookOffer(m *courseMap, book int32, now time.Time) courseStep {
	budget := s.qaBookBudget(now, 0)
	from := position(s.selected)
	var best qaOutfit
	var distance float64
	for _, v := range m.books {
		if v.id != book || v.price <= 0 || v.price > budget {
			continue
		}
		d := distance3(from, v.vendor.location())
		if d > 12000 || best.vendor != nil && (v.price > best.price || v.price == best.price && (d > distance || d == distance && !v.before(best))) {
			continue
		}
		best, distance = v, d
	}
	if best.vendor == nil {
		return courseStep{}
	}
	best.count = 1
	cart := [2]offer{best.offer}
	if !s.fitsStock(cart) {
		return courseStep{}
	}
	return courseStep{npc: best.vendor.data.ID, list: best.list, buy: best.offer, restock: &supplyRun{vendor: best.vendor, field: from, cart: cart, budget: budget}}
}

// buyStock has already checked the opened shop and the exact spawn.
func (s *play) qaBookOrder(n *npc, step courseStep, now time.Time) bool {
	v, run := step.buy, step.restock
	if v.count != 1 || v.price <= 0 || v.price > run.budget || v.price > s.qaBookBudget(now, run.back.fare) || run.cart != [2]offer{v} ||
		n.data.Type != "Merchant" || !slices.Contains(s.game.shops[step.list].NPCs, n.data.ID) ||
		!hasBypass(n.data.pages[0], fmt.Sprintf("npc_%%objectId%%_Buy %d", step.list)) || !s.fitsStock(run.cart) {
		return false
	}
	if !slices.ContainsFunc(s.qaMissingBooks(), func(lesson skillLearn) bool { return lesson.Books[0].ID == v.id }) {
		return false
	}
	return slices.ContainsFunc(s.offers(n), func(live offer) bool { return live.id == v.id && live.price == v.price })
}
