package interlude

import "time"

// Eight recent engagements, separately for Soulshot and magic charges.
// A respawn of the same target after an XP award starts another sample.
type huntConsumption struct {
	target int32
	xp     int64
	counts [8]uint8
	slot   int
}

func (h *huntConsumption) record(target int32, xp int64) {
	if h.target != target || h.xp != xp {
		h.target, h.xp = target, xp
		h.slot = (h.slot + 1) % len(h.counts)
		h.counts[h.slot] = 0
	}
	if h.counts[h.slot] < 60 {
		h.counts[h.slot]++
	}
}
func (h huntConsumption) packs() int32 {
	var fights, total int32
	for _, count := range h.counts {
		if count > 0 {
			fights++
			total += int32(count)
		}
	}
	if fights == 0 {
		return 20
	}
	// Aim for eight further fights, with a cap for exceptional fights.
	return min(60, (total*8+fights-1)/fights)
}

type townLeg struct {
	gate    *npc
	index   int
	landing point
	fare    int32
	seconds float64
}

// The default is a direct walk. Compare one normal gate per leg against
// it, including walking to and from the gate and a short interaction delay.
func (m *courseMap) townLeg(s *play, from, to point, limit int32, now time.Time) townLeg {
	speed := float64(s.speed())
	best := townLeg{seconds: distance3(from, to) / speed}
	level := s.base().level
	for _, gate := range m.gates {
		approach := distance3(from, gate.location()) / speed
		if approach+3 >= best.seconds+float64(best.fare) {
			continue
		}
		for i, d := range s.game.gates[gate.data.ID] {
			fare := d.normalCost(level, s.activeSlot > 0, now)
			if !d.allowed(level) || fare > limit {
				continue
			}
			landing := point{d.X, d.Y, d.Z}
			secs := approach + 3 + distance3(landing, to)/speed
			// At most one adena per second saved. Walking wins ties.
			if secs+float64(fare) >= best.seconds+float64(best.fare) {
				continue
			}
			if _, ok := s.game.geo.entrySurface(landing); !ok {
				continue
			}
			best = townLeg{gate, i, landing, fare, secs}
		}
	}
	return best
}

// Sale proceeds are unknown until the merchant accepts the exact items.
// Never finance the journey against them.
func (s *play) saleRoute(m *courseMap, n *npc, now time.Time) *supplyRun {
	if n == nil || s.game.geo == nil {
		return nil
	}
	from, to := position(s.selected), n.location()
	if distance3(from, to) > 12000 {
		return nil
	}
	return &supplyRun{vendor: n, field: from, out: m.townLeg(s, from, to, 0, now), back: m.townLeg(s, to, from, 0, now)}
}

// A gate may disappear or change price while the traveller is approaching.
// Once rejected or attempted, continue this leg on foot, never pay twice.
func (l *townLeg) travel(s *play, to point, now time.Time) error {
	if n := l.gate; n != nil {
		routes := s.game.gates[n.data.ID]
		if l.index >= 0 && l.index < len(routes) {
			d := routes[l.index]
			level := s.base().level
			if d.allowed(level) && (point{d.X, d.Y, d.Z}) == l.landing && d.cost(level, time.Now()) <= l.fare && s.count(57) >= l.fare {
				from := position(s.selected)
				at, approaching := s.qaGateWaypoint(from, n)
				if approaching || distance3(from, at) > 220 {
					return s.walkCourseLeg(at, now)
				}
				l.gate = nil
				if s.visible[n.id] == n {
					return s.visitGate(n, l.index, now)
				}
			}
		}
		l.gate = nil
	}
	return s.walkCourseLeg(to, now)
}
