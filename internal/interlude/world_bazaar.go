package interlude

import "time"

type botBazaar struct {
	street                 *streetWalk
	streetAfter            time.Time
	lastWindow             int32
	square                 *squareBoard
	neighbours             *neighbourDesk
	meet                   *bazaarDesk
	stock                  *stockBook
	loaded                 bool
	visit                  *marketVisit
	retry, reopen, closeAt time.Time
	rates                  map[int32]int32
	sold                   map[int32]bool
}

type marketVisit struct {
	peer          *play
	buyer, moving bool
	until         time.Time
	fare          int32
	arrived       bool
}

func (b *botBazaar) sale(id int32) {
	if b.sold != nil {
		b.sold[id] = true
	}
}
func (s *play) ask(r craftRecipe) int32 {
	rate := s.bazaar.rates[r.ID]
	if rate == 0 {
		rate = 100
	}
	return max(1, int32(int64(s.game.defs[r.Output.ID].price)*int64(rate)/2000))
}

func (b *botBazaar) reprice(rows []listing) {
	if b.rates == nil {
		b.rates = make(map[int32]int32)
	}
	for _, a := range rows {
		rate := b.rates[a.id]
		if rate == 0 {
			rate = 100
		}
		if b.sold[a.id] {
			rate += 10
		} else {
			rate -= 10
		}
		b.rates[a.id] = min(150, max(60, rate))
	}
	b.sold = nil
}

func (s *play) openForBusiness() bool {
	return s.worldBot && s.stall != nil && s.sitting && s.shopIdle() && s.actor.match.Load() == nil
}

func (s *play) startBazaar(now time.Time) error {
	s.bazaar.reopen = now.Add(time.Minute)
	var rows []listing
	for _, id := range s.botBook {
		r, ok := s.game.recipes[id]
		d := s.game.defs[r.Output.ID]
		if !ok || r.Level > s.craftRank() || r.Cost.MP > s.mp || d.price <= 0 || d.category == 3 || d.grade != "C" && d.grade != "B" && d.grade != "A" && d.grade != "S" {
			continue
		}
		rows = append(rows, listing{id, s.ask(r)})
		if len(rows) == 32 {
			break
		}
	}
	if len(rows) == 0 {
		return nil
	}
	menu := packet{0xb2}.ints(int32(len(rows)))
	for _, a := range rows {
		menu = menu.ints(a.id, a.price)
	}
	for _, cmd := range []packet{packet{0x45}.ints(37, 0).bytes(0), packet{0xb1}.text("Forge C / B / A / S"), menu} {
		if err := s.process(s.ctx, cmd); err != nil {
			return err
		}
	}
	if s.stall == nil {
		return s.closeShop()
	}
	s.bazaar.stock = s.stockOffers()
	s.publishPeer()
	s.bazaar.sold = map[int32]bool{}
	s.bazaar.closeAt = now.Add(90 * time.Second)
	return nil
}

// Loaded, usable gatekeepers identify the town areas in this world.
func (m *courseMap) town(at point) bool {
	for _, n := range m.gates {
		if distance3(at, n.location()) <= 1600 {
			return true
		}
	}
	return false
}

func (m *courseMap) fare(s *play, to point, now time.Time) (int32, bool) {
	gate, i := m.gate(s, to, now)
	if gate == nil || distance3(position(s.selected), gate.location()) > 1600 {
		return 0, false
	}
	d := s.game.gates[gate.data.ID][i]
	// Reserve the undiscounted price even if the night discount expires.
	fee := d.Fee
	if s.base().level <= 40 {
		fee = 0
	}
	return fee, distance3(to, point{d.X, d.Y, d.Z}) <= 1200 && fee <= s.count(57)/2
}

// Compare the cost of taking the buyer to a workshop and bringing an
// idle smith to the buyer. Never move a member away from a hunting team.
func (m *courseMap) matchTown(b *play, smiths []*play, solo map[*play]bool, now time.Time) bool {
	if len(m.gates) == 0 || !m.town(position(b.selected)) {
		return false
	}
	var chosen *play
	var buyerMoves bool
	var best int64
	var fare int32
	checked := 0
	for _, s := range smiths {
		if s == b || !solo[s] || s.bazaar.visit != nil || now.Before(s.bazaar.retry) || distance3(position(b.selected), position(s.selected)) < 4500 || !m.town(position(s.selected)) {
			continue
		}
		checked++
		if checked > 16 {
			break
		}
		r, fee, buy := b.estimate(s)
		if r.ID == 0 {
			continue
		}
		total := int64(fee)
		for _, v := range buy {
			total += int64(v.cost)
		}
		for _, outbound := range []bool{true, false} {
			mover, other := b, s
			if !outbound {
				if s.stall != nil {
					continue
				}
				mover, other = s, b
			}
			cost, ok := m.fare(mover, position(other.selected), now)
			if !ok || outbound && total+int64(cost) > int64(b.count(57)/2) || !outbound && cost >= fee {
				continue
			}
			if value := total + int64(cost); chosen == nil || value < best {
				chosen, buyerMoves, best, fare = s, outbound, value, cost
			}
		}
	}
	if chosen == nil {
		return false
	}
	until := now.Add(75 * time.Second)
	if chosen.stall != nil {
		if chosen.bazaar.closeAt.Before(until) {
			until = chosen.bazaar.closeAt
		}
	}
	if until.Sub(now) < 15*time.Second {
		return false
	}
	b.bazaar.visit = &marketVisit{peer: chosen, buyer: true, moving: buyerMoves, until: until, fare: fare}
	chosen.bazaar.visit = &marketVisit{peer: b, moving: !buyerMoves, until: until, fare: fare}
	return true
}

func (s *play) endVisit(now time.Time) {
	if v := s.bazaar.visit; v != nil {
		if other := v.peer.bazaar.visit; other != nil && other.peer == s {
			v.peer.bazaar.visit = nil
			v.peer.bazaar.retry = now.Add(2 * time.Minute)
		}
		s.bazaar.visit = nil
		s.bazaar.retry = now.Add(2 * time.Minute)
	}
}

func (t *huntingParty) marketPulse(now time.Time) (bool, error) {
	for _, s := range t.members {
		if active, err := s.waitSquarePurchase(t, now); active || err != nil {
			return active, err
		}
		if s.waitSquareReply(t, now) {
			return true, nil
		}
		if v := s.bazaar.street; v != nil {
			if busy, err := v.pulse(t, now); busy || err != nil {
				return busy, err
			}
		}
		if s.stall == nil && s.bazaar.visit == nil {
			continue
		}
		free := len(t.members) == 1 && s.ownsCharacter() && s.actor.roster() == nil && s.actor.match.Load() == nil && s.health >= s.base().hp*.8 && s.auto == nil && len(s.pending) == 0
		if v := s.bazaar.visit; v != nil && (!free || !now.Before(v.until) || !v.peer.ownsCharacter()) {
			s.endVisit(now)
		}
		if s.stall != nil {
			if free && now.Before(s.bazaar.closeAt) {
				return true, nil
			}
			if !now.Before(s.bazaar.closeAt) {
				if err := s.saveRates(); err != nil {
					return false, err
				}
			}
			s.endVisit(now)
			s.bazaar.reopen = now.Add(2 * time.Minute)
			return true, s.closeShop()
		}
		v := s.bazaar.visit
		if v == nil {
			continue
		}
		if !v.moving || len(s.move.path) > 0 || len(s.move.remaining) > 0 {
			return true, nil
		}
		from, to := position(s.selected), position(v.peer.selected)
		d := distance3(from, to)
		if d >= 65 && d <= 145 && (v.buyer || s.shopSite()) {
			return true, nil
		}
		if d > 4500 {
			cost, ok := t.campus.fare(s, to, now)
			if !ok || v.arrived || cost > v.fare {
				s.endVisit(now)
				return false, nil
			}
			err := t.campus.walk(s, to, now)
			v.arrived = distance3(position(s.selected), to) < 1500
			return true, err
		}
		if from.x < to.x {
			to.x -= 125
		} else {
			to.x += 125
		}
		return true, t.campus.walk(s, to, now)
	}
	return false, nil
}
