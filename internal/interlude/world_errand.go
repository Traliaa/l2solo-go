package interlude

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"l2solo/internal/storage"
)

// Batch only new admissions. A party can be re-formed with different members
// after restart, so the return point belongs to the individual runner.
func (w *worldTrio) loadErrands(ctx context.Context, sessions []*play) error {
	if w.g.server.ID != 1 || !w.campus.errands {
		return nil
	}
	ids := make([]string, len(sessions))
	byID := make(map[int32]*play, len(ids))
	for i, s := range sessions {
		ids[i] = strconv.Itoa(int(s.selected.ObjectID))
		byID[s.selected.ObjectID] = s
	}
	rows, err := w.g.q.ActiveErrands(ctx, strings.Join(ids, ","))
	if err != nil {
		return err
	}
	for _, r := range rows {
		byID[r.Actor].errand = &r
	}
	return nil
}

func (p *huntingParty) safeDeparture() bool {
	if p.scattered() || p.playerPull() != nil || p.underAttack() {
		return false
	}
	for _, s := range p.members {
		if !s.inside || s.health < .4*s.base().hp || s.errand != nil {
			return false
		}
	}
	return true
}

func (s *play) startErrand(step courseStep) error {
	r := step.restock
	f := r.field
	e := storage.BotErrand{Actor: s.selected.ObjectID, FieldX: f.x, FieldY: f.y, FieldZ: f.z, Vendor: r.vendor.data.ID, Shop: step.list}
	if err := s.game.q.StartErrand(s.ctx, storage.StartErrandParams{Actor: e.Actor, FieldX: e.FieldX, FieldY: e.FieldY, FieldZ: e.FieldZ, Vendor: e.Vendor, Shop: e.Shop}); err != nil {
		return err
	}
	s.errand = &e
	return nil
}

// Commit the return intent BEFORE sending a trade. A crash in this gap can
// postpone a purchase, but can never replay a committed request on login.
func (s *play) markReturning() error {
	if s.errand == nil {
		return nil
	}
	n, err := s.game.q.ReturningErrand(s.ctx, s.selected.ObjectID)
	if err != nil {
		return err
	}
	if n != 1 {
		return errRefused
	}
	s.errand.HeadingBack = true
	return nil
}
func (s *play) finishErrand() error {
	if s.errand == nil {
		return nil
	}
	if err := s.game.q.FinishErrand(s.ctx, s.selected.ObjectID); err != nil {
		return err
	}
	s.errand = nil
	return nil
}

// A failed shopping approach must not retire the saved field from town.
// Commit a single return attempt before walking, as on readmission.
func (p *huntingParty) stopCourse(now time.Time) (bool, error) {
	trip := p.trip
	s := trip.actor
	if s.inside {
		if run := trip.step.restock; run != nil && !trip.back && trip.step.sale == nil && trip.step.list > 0 &&
			!s.qaPilot && s.worldBot && s.game.server.ID == 1 && strings.HasPrefix(s.user, "w1_starter_") &&
			s.ownsCharacter() && distance3(position(s.selected), run.field) >= 240 {
			if err := s.markReturning(); err != nil {
				return true, err
			}
			trip.back = true
			trip.stalled = time.Time{}
			trip.until = now.Add(8 * time.Minute)
			run.back = townLeg{}
			return true, nil
		}
		if err := s.finishErrand(); err != nil {
			return true, err
		}
	}
	p.trip = nil
	p.nextCourse = now.Add(time.Minute)
	return false, nil
}

// Requote an interrupted outbound visit from the current bag. Walk both
// remaining legs: a previously paid teleport must never be charged again.
func (p *huntingParty) resumeErrand(now time.Time) {
	if p.trip != nil || p.campus == nil {
		return
	}
	for i, s := range p.members {
		e := s.errand
		if e == nil {
			continue
		}
		f := point{e.FieldX, e.FieldY, e.FieldZ}
		r := &supplyRun{field: f}
		trip := &courseTrip{actor: s, step: courseStep{restock: r}, back: true, until: now.Add(8 * time.Minute)}
		p.trip = trip
		p.turn = (i + 1) % len(p.members)
		if e.Shop == 0 {
			trip.step.sale = &lootSale{}
		}
		// Pele is also a local shop. Only restore the long QA route
		// when its saved departure was in the Orc Village area.
		if s.qaPilot && len(p.members) == 1 && s.worldBot && s.game.server.ID == 1 && e.Vendor == 31952 && e.Shop == 3195201 && distance3(f, qaOrcLanding) <= 16000 {
			r.qaRemote = true
			trip.step.npc = e.Vendor
			return
		}
		if e.HeadingBack {
			return
		}
		// An interrupted purchase can predate the first profession.
		// Finish the saved trip through the normal return path before
		// starting Sorius, without repeating the outbound shop command.
		if s.qaPilot && e.Shop != 0 && s.selected.ClassID == 18 && s.journal[406] == 0 && s.careerStep(p.campus).npc == 30327 && len(p.campus.byID[30327]) > 0 {
			return
		}
		for _, n := range p.campus.byID[e.Vendor] {
			if n.data.Type != "Merchant" || distance3(f, n.location()) > 12000 {
				continue
			}
			var step courseStep
			if e.Shop == 0 {
				// byID also holds quest NPCs excluded from optional trade.
				// Reapply the same seller index on QA readmission.
				if s.qaPilot && !slices.Contains(p.campus.buyers, n) {
					continue
				}
				lines := s.lootPlan(p.campus).Sell
				if len(lines) == 0 {
					return
				}
				step = dialog(e.Vendor, fmt.Sprintf("npc_%d_Sell", n.id))
				step.sale = &lootSale{campus: p.campus, vendor: n, lines: lines}
			} else {
				var plan courseStep
				if s.qaPilot {
					plan = s.qaSupplies(p.campus, now)
				} else {
					plan = s.townSupplies(p.campus)
				}
				if plan.restock == nil || plan.restock.vendor != n || plan.list != e.Shop {
					continue
				}
				step = dialog(e.Vendor, fmt.Sprintf("npc_%d_Buy %d", n.id, e.Shop))
				step.list = e.Shop
				step.buy = plan.buy
				r.budget, r.cart = plan.restock.budget, plan.restock.cart
			}
			r.vendor = n
			step.restock = r
			trip.target, trip.step, trip.back = n, step, false
			return
		}
		return
	}
}
