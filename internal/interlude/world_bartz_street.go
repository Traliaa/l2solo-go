package interlude

import (
	"os"
	"time"
)

// Street, adapted to the CT0 market loop. Only the walker owns an
// intention. Nothing on the merchant, its stock or a player is reserved.
type streetDesk struct {
	walks []*streetWalk
	slow  time.Time
	turn  int
	next  time.Time
}

type streetWalk struct {
	thread              *streetThread
	input               *streetInput
	ingress, spokeUntil time.Time
	world               *worldTrio
	group               *huntingParty
	walker              *play
	owner, merchant     *participant
	lot                 neighbourLot
	origin, goal        point
	expires, pause      time.Time
	started, returning  bool
}

func (w *worldTrio) streetEnabled() bool {
	return !w.qa && bartzStallsEnabled(w.g) && w.g.geo != nil && os.Getenv("L2SOLO_BARTZ_STREET") == "1"
}

func (w *worldTrio) streetTown(at point) bool {
	return giranCenter(at) && absDelta(at.z, -3464) <= 100 && w.campus.town(at)
}

func (w *worldTrio) streetFree(p *huntingParty, s *play, now time.Time) bool {
	b := &w.giranStalls.square
	return giranSolo(p, s, now) && w.giranQuoter(s) && w.streetTown(position(s.selected)) &&
		!w.giranTravelBusy(p) && !w.peerTrade.busy(p) && p.raid.plan == nil && p.raid.mass == nil &&
		!p.resting && !p.waitingParty && !now.Before(s.woundedUntil) && s.actor.offenseUntil.Load() <= now.UnixNano() &&
		!s.giranShiftThreat() && !s.managing && s.warehouse == nil && s.storeMenu == 0 && s.enchantObject == 0 &&
		(b.draft == nil || b.draft.author != s) && (b.reply == nil || b.reply.asker != s) && (b.purchase == nil || b.purchase.reply.asker != s)
}

// Run after the ordinary market consumers. Only one new walk per world
// per 15 seconds, with a rotating bounded search even on a crowded server.
func (w *worldTrio) streetPulse(now time.Time) {
	m := &w.giranStalls
	d := &m.street
	if !w.streetEnabled() || now.Before(d.next) || len(m.active) == 0 {
		return
	}
	d.next = now.Add(3 * time.Second)
	attempts := 0
	for range min(48, len(w.parties)) {
		p := w.parties[d.turn%len(w.parties)]
		d.turn = (d.turn + 1) % len(w.parties)
		s := w.squareAvailable(p, now)
		if s == nil || s.bazaar.street != nil || now.Before(s.bazaar.streetAfter) || !w.streetFree(p, s, now) {
			continue
		}
		if lot, goal, ok := w.streetWindow(s, now); ok {
			s.bazaar.street = &streetWalk{world: w, group: p, walker: s, owner: s.actor, merchant: lot.shop.actor, lot: lot, origin: position(s.selected), goal: goal, expires: now.Add(28 * time.Second)}
			d.track(s.bazaar.street, now)
			s.bazaar.streetAfter = now.Add(5 * time.Minute)
			s.bazaar.lastWindow = lot.shop.actor.id
			d.next = now.Add(15 * time.Second)
			return
		}
		attempts++
		if attempts >= 3 {
			return
		}
	}
}

func (w *worldTrio) streetWindow(s *play, now time.Time) (neighbourLot, point, bool) {
	from := position(s.selected)
	var best neighbourLot
	distance := float64(901)
	for shop, until := range w.giranStalls.active {
		if shop == s || shop.actor == nil || shop.actor.id == s.bazaar.lastWindow || !until.After(now.Add(15*time.Second)) ||
			!w.squareSeller(s, shop, now) {
			continue
		}
		at := position(shop.selected)
		d := distance3(from, at)
		if d < 280 || d > 900 || d > distance || d == distance && best.shop.actor.id < shop.actor.id || !w.streetTown(at) || absDelta(at.z, from.z) > 48 {
			continue
		}
		for _, r := range shop.store.lines {
			l := neighbourLot{shop, shop.store, r}
			if l.live() {
				best, distance = l, d
				break
			}
		}
	}
	if best.shop == nil {
		return neighbourLot{}, point{}, false
	}
	shop := position(best.shop.selected)
	var goal point
	nearest := distance + 160
	for _, offset := range [...]point{{140, 0, 0}, {-140, 0, 0}, {0, 140, 0}, {0, -140, 0}, {100, 100, 0}, {100, -100, 0}, {-100, 100, 0}, {-100, -100, 0}} {
		at := point{shop.x + offset.x, shop.y + offset.y, shop.z}
		floor, ok := w.g.geo.entrySurface(at)
		if !ok || floor.mask != 15 || absDelta(floor.z, shop.z) > 32 {
			continue
		}
		at.z = floor.z
		if d := distance3(from, at); d < nearest && w.streetLeg(s, at) && w.g.geo.canSeeTarget(at, shop) && w.g.geo.canSeeTarget(shop, at) {
			goal, nearest = at, d
		}
	}
	return best, goal, goal != (point{})
}

func (w *worldTrio) streetLeg(s *play, to point) bool {
	from := position(s.selected)
	geo := w.g.geo
	floor, ok := geo.entrySurface(to)
	return w.streetTown(to) && ok && floor.z == to.z && floor.mask == 15 && absDelta(from.z, to.z) <= 48 &&
		w.giranVacant(s, to) && geo.canSeeTarget(from, to) && geo.canMoveToTarget(from, to, geoPolicy{})
}

func (v *streetWalk) finish() (bool, error) {
	s := v.walker
	v.world.giranStalls.street.drop(v)
	s.bazaar.street = nil
	if v.started && s.actor == v.owner && s.ownsCharacter() && len(s.move.path) > 0 && s.move.path[len(s.move.path)-1] == v.goal {
		return false, s.send(s.stopMoving())
	}
	return false, nil
}

// Movement itself is advanced by the ordinary party tick. An interruption
// releases control on the same tick, even during the pause at the window.
func (v *streetWalk) pulse(p *huntingParty, now time.Time) (bool, error) {
	w, s := v.world, v.walker
	if !w.streetEnabled() || !now.Before(v.expires) || p != v.group || s.actor != v.owner || !w.streetFree(p, s, now) {
		return v.finish()
	}
	if !v.returning && (v.lot.shop.actor != v.merchant || !w.squareSeller(s, v.lot.shop, now) || !v.lot.live()) {
		return v.finish()
	}
	v.pump(now)
	if v.started {
		if !w.giranVacant(s, v.goal) {
			return v.finish()
		}
		if len(s.move.path)+len(s.move.remaining) > 0 {
			return true, nil
		}
		if distance3(position(s.selected), v.goal) > 5 || v.returning {
			return v.finish()
		}
		if v.pause.IsZero() {
			v.pause = now.Add(4 * time.Second)
		}
		if now.Before(v.pause) {
			return true, nil
		}
		v.goal = v.origin
		v.returning = true
		v.started = false
	}
	if w.squareAvailable(p, now) != s || !w.streetLeg(s, v.goal) {
		return v.finish()
	}
	move := s.approach(v.goal, 0, false, now)
	if move == nil {
		return v.finish()
	}
	v.started = true
	return true, s.send(move)
}
