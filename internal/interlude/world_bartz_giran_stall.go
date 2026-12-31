package interlude

import (
	"math"
	"os"
	"time"
)

type bartzStallMarket struct {
	street      streetDesk
	square      squareBoard
	neighbours  neighbourDesk
	meet        bazaarDesk
	sale        giranSale
	shotChecked time.Time
	survey      giranSurvey
	shifts      map[*play]chan goodsRequest
	after       map[int32]*giranAfter
	sweep       time.Time
	quotes      map[*play]*giranStallQuote
	nextQuote   time.Time
	travel      giranTravel
	active      map[*play]time.Time
	next        time.Time
	turn        int
}

func bartzStallsEnabled(g *Game) bool {
	return g.server.ID == 1 && os.Getenv("L2SOLO_BARTZ_STALLS") == "1"
}

func bartzStallBusy(p *huntingParty) bool {
	for _, s := range p.members {
		if s.store != nil && s.store.requests != nil {
			return true
		}
	}
	return false
}

// Only the world loop sets launch, for the duration of a CT0 menu sequence.
// Ordinary players and direct player-to-player trading retain their guards.
func (s *play) privateOwnerReady() bool {
	if s.launch == nil {
		return s.marketReadyPlayer()
	}
	return s.worldBot && !s.qaPilot && !s.localMapBot && bartzStallsEnabled(s.game) && s.shopIdle() &&
		s.actor.mapBot && s.store == nil && s.stall == nil && !s.sitting && s.mount == 0 && !s.managing && s.actor.match.Load() == nil
}

func (s *play) nearPrivate(a *participant, v *privateStore) bool {
	if v == nil || v.requests == nil {
		return s.nearTrader(a)
	}
	if !bartzStallsEnabled(s.game) || a == nil || a == s.actor || !a.mapBot || s.game.geo == nil {
		return false
	}
	look := a.view.Load()
	from := position(s.selected)
	return look.selectable(from) && look.store == v && giranCenter(look.point) && distance3(from, look.point) <= 150 &&
		s.game.geo.canSeeTarget(from, look.point) && s.game.geo.canSeeTarget(look.point, from)
}

// GiranMarket.sell and buy. CT0 buy stores require the owner to have a
// sample in their inventory. Never create one or spend future proceeds.
func (t *worldTrio) stallList(s *play, now time.Time) (byte, []goodsLine) {
	var lines []goodsLine
	seen := map[int32]bool{}
	room := int64(math.MaxInt32 - s.count(57))
	lots := t.collectGiranLots(s, now, t.shotTradeEnabled(s))
	pressure := t.giranPressure(s, now)
	t.rankGiranLots(lots, pressure)
	t.preferGiranRepeat(s, lots, now)
	for _, l := range lots {
		id, ref := l.v.ItemID, l.v.def.price
		if seen[id] {
			continue
		}
		price := t.giranAsk(id, ref, l.product.kind == giranEquipment, pressure[id])
		value := int64(price) * int64(l.qty)
		if price < giranFloor(ref) || value > room {
			continue
		}
		lines = append(lines, goodsLine{object: l.v.ObjectID, item: id, qty: l.qty, price: price})
		seen[id] = true
		room -= value
		if len(lines) == 5 {
			break
		}
	}
	if len(lines) > 0 {
		return 1, lines
	}
	budget := min(s.kitBudget(), (s.count(57)-5000)/3)
	if budget <= 0 {
		return 0, nil
	}
	pouch := s.shotPouch()
	for _, id := range []int32{1060, pouch.preferred} {
		h := s.findItem(id)
		if h == nil || id <= 0 || h.Quantity <= 0 || h.EnchantLevel != 0 || h.CharacterID != s.actor.id || s.marketItem(h.ObjectID, 1, 0) == nil {
			continue
		}
		d := h.def
		if !d.stackable || d.temporary || d.price <= 0 || d.price > 50000 || d.weight < 0 || d.noSale || d.noDestroy || d.noDrop || d.petRestricted || d.petSpecies != "" {
			continue
		}
		price := min((d.price*80+50)/100, t.giranCeiling(id, d.price))
		if price < giranFloor(d.price) {
			continue
		}
		qty := min(int32(10), budget/price)
		if id == 1060 {
			if d.potion == nil || h.Quantity >= 5 || h.Quantity+qty < 5 || !s.potion.next.IsZero() {
				continue
			}
		} else {
			if pouch.cost <= 0 || pouch.stock > 300 || s.usableCharge(id, pouch.kind) != pouch.cost {
				continue
			}
			qty = min(100, budget/price)
			qty -= qty % pouch.cost
		}
		_, weight := s.kitRoom()
		if qty > 0 && int64(qty)*int64(d.weight) < weight && s.fitsStock([2]offer{{id: id, count: qty}}) {
			return 3, []goodsLine{{item: id, qty: qty, price: price}}
		}
	}
	return 0, nil
}

func (s *play) openBartzStall(mode byte, lines []goodsLine) error {
	title := "Продам снаряжение"
	if lines[0].item == 1060 {
		title = "Продам зелья здоровья"
	} else if s.game.defs[lines[0].item].shot() != 0 {
		title = "Продам заряды"
	}
	start, sign := byte(0x73), byte(0x77)
	list := packet{0x74}.ints(0, int32(len(lines)))
	if mode == 3 {
		start, sign = 0x90, 0x94
		title = "Куплю заряды"
		if lines[0].item == 1060 {
			title = "Куплю зелья здоровья"
		}
		list = packet{0x91}.ints(int32(len(lines)))
	}
	for _, line := range lines {
		if mode == 3 {
			list = list.ints(line.item, 0)
		} else {
			list = list.ints(line.object)
		}
		list = list.ints(line.qty, line.price)
	}
	s.launch = make(chan goodsRequest)
	defer func() {
		s.launch = nil
		if s.store == nil {
			s.retailState = retailState{}
		}
	}()
	for _, cmd := range []packet{{start}, packet{sign}.text(title), list} {
		if err := s.process(s.ctx, cmd); err != nil {
			return err
		}
		if s.store == nil && s.storeMenu != mode {
			break
		}
	}
	return nil
}

func (t *worldTrio) bartzStalls(now time.Time) error {
	m := &t.giranStalls
	m.meet.pulse(t, now)
	m.square.closed = nil
	m.neighbours.expire(t.g, now)
	m.sale.expire(now)
	t.expireGiranBooks(now)
	enabled := !t.qa && bartzStallsEnabled(t.g)
	if !enabled && len(m.active) == 0 {
		return nil
	}
	survey := enabled && os.Getenv("L2SOLO_BARTZ_GIRAN_SURVEY") == "1"
	if survey {
		m.survey.sample(t.g, now)
	}
	for s, until := range m.active {
		if s.actor == nil || !s.inside || s.store == nil || s.store.requests == nil {
			t.closeGiranBook(s, giranInterrupted, now)
			delete(m.shifts, s)
			delete(m.quotes, s)
			delete(m.active, s)
			continue
		}
		if job := t.peerTrade.pending; job != nil && job.seller == s {
			continue
		}
		shift := m.shifts[s] == s.store.requests
		expired := !now.Before(until)
		unsafe := !enabled || !s.sitting || !s.shopIdle() || s.actor.match.Load() != nil || s.health <= .55*s.base().hp ||
			s.actor.roster() != nil || s.inSiege(s.battlefield) || !giranCenter(position(s.selected)) || shift && s.giranShiftThreat()
		if shift && expired && !unsafe && t.waitGiranShift(s, until, now) {
			continue
		}
		if unsafe || expired {
			// A terminal deadline or danger cannot take another payment.
			// Explicitly answer a sender already waiting on this inbox.
			if shift {
				select {
				case r := <-s.store.requests:
					r.result <- errRefused
				default:
				}
			}
			delete(m.shifts, s)
			delete(m.quotes, s)
			delete(m.active, s)
			prior := s.bazaar.reopen
			s.bazaar.reopen = now.Add(time.Minute)
			reason := giranInterrupted
			if expired && (!shift || !unsafe) {
				reason = giranExpired
			}
			t.closeGiranBook(s, reason, now)
			if shift && reason == giranExpired {
				s.leaveGiranShift(now)
			}
			if shift && prior.After(s.bazaar.reopen) {
				s.bazaar.reopen = prior
			}
			if err := s.closePrivate(); err != nil {
				return err
			}
			if expired && !unsafe && m.square.closed == nil && squareEnabled(t.g) {
				m.square.closed = s
			}
			continue
		}
		// The hunting tick, including inbox delivery, is suspended for
		// seated traders. Never process another message during settlement.
		if len(s.inbox) > 0 && s.bartzTradeTalkEnabled() {
			if t.neighboursEnabled() {
				s.bazaar.neighbours = &m.neighbours
			}
			if !t.qa && os.Getenv("L2SOLO_BARTZ_BAZAAR") == "1" {
				s.bazaar.meet = &m.meet
			}
			err := s.socialTick()
			s.bazaar.neighbours = nil
			s.bazaar.meet = nil
			if err != nil {
				return err
			}
		}
		if t.peerTrade.pending == nil {
			select {
			case r := <-s.store.requests:
				t.acceptStallOrder(s, r)
			default:
			}
		}
	}
	if !enabled || t.peerTrade.pending != nil {
		return nil
	}
	if t.giranDemandEnabled() && t.peerTrade.history.loading != nil && t.peerTrade.history.prices == nil {
		return nil
	}
	if len(m.quotes) > 0 && !now.Before(m.nextQuote) && (t.giranCompetition() || t.giranDemandEnabled()) {
		if err := t.refreshGiranQuote(now); err != nil {
			return err
		}
	}
	t.neighbourPulse(now)
	if now.Before(m.next) || len(m.active) >= 120 {
		return nil
	}
	m.next = now.Add(3 * time.Second)
	window := min(len(t.parties), 80)
	rank := survey && m.survey.average > 0 && !m.survey.fair
	m.survey.fair = false
	var ranked []giranCandidate
	n := window
	if rank {
		ranked = t.rankedStalls(now, window)
		n = len(ranked)
	}
	for i := range n {
		var s *play
		if rank {
			s = ranked[i].s
		} else {
			p := t.parties[m.turn%len(t.parties)]
			m.turn = (m.turn + 1) % len(t.parties)
			s = t.localStallCandidate(p, now, survey)
			if s == nil {
				continue
			}
		}
		mode, lines := t.stallList(s, now)
		if len(lines) == 0 {
			continue
		}
		if err := t.admitGiranStall(s, mode, lines, now); err != nil {
			return err
		}
		// If all proposed shots were clan issues, resume the queue on the
		// next pass instead of spending every tick on the same first owner.
		if s.store != nil || m.shotChecked.Equal(now) && !m.shotChecked.IsZero() {
			m.survey.fair = rank
			return nil
		}
	}
	if rank && window > 0 {
		m.turn = (m.turn + window) % len(t.parties)
	}
	return nil
}

func (t *worldTrio) admitGiranStall(s *play, mode byte, lines []goodsLine, now time.Time) error {
	m := &t.giranStalls
	if mode == 1 && t.shotTradeEnabled(s) {
		lines = t.confirmShotLots(s, lines, now)
	}
	if len(lines) == 0 || len(m.active) >= 120 {
		return nil
	}
	base := lines
	compete := t.giranCompetition() && t.giranQuoter(s)
	demand := mode == 1 && t.giranDemandEnabled() && t.giranQuoter(s)
	if j := m.travel.trips[s]; j != nil && j.cargo.item != 0 {
		compete, demand = false, false // A broker's fixed quote includes the fare.
	}
	if compete {
		lines = t.competingLines(s, mode, lines, base, now)
	}
	if err := s.openBartzStall(mode, lines); err != nil {
		return err
	}
	if s.store != nil {
		if m.active == nil {
			m.active = map[*play]time.Time{}
		}
		m.active[s] = t.giranShiftEnd(s, now)
		t.openGiranBook(s, now)
		if compete || demand {
			if m.quotes == nil {
				m.quotes = make(map[*play]*giranStallQuote)
			}
			m.quotes[s] = &giranStallQuote{base: base, store: s.store, due: now.Add(giranQuoteDelay)}
		}
	}
	return nil
}
