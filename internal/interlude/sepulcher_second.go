package interlude

import (
	"math/rand/v2"
	"time"
)

// CT0 FourSepulchers.WAVE_DEFEATED_CHECK only tracks the second
// wave, even when some first-room opponents survived the officer.
var tombSecondBoxes = [4]point{{183868, -85577, -7216}, {182151, -88962, -7216}, {173206, -83929, -7216}, {175619, -80094, -7216}}

const allBeetles = 1<<10 - 1

type tombSecond struct {
	GateUntil    int64
	Round        int
	Dead         uint16
	Check        int64
	Last         [3]int32
	Ready, Taken bool
}

func (st tombRecord) validSecond(end time.Time, d *dwarfPack, i int) bool {
	b := st.Second
	if b.GateUntil == 0 {
		return b == (tombSecond{})
	}
	if !st.Taken || b.GateUntil < st.Opens+15000 || b.GateUntil > end.UnixMilli()+15000 || len(d.secondRoom[i]) != 10 {
		return false
	}
	if b.Round == 0 {
		return b == (tombSecond{GateUntil: b.GateUntil})
	}
	if b.Round < 1 || b.Dead > allBeetles || b.Check < b.GateUntil-10000 || b.Ready && b.Dead != allBeetles || b.Taken && !b.Ready {
		return false
	}
	return b.Dead != allBeetles || d.sepulchers[i].includes(point{b.Last[0], b.Last[1], b.Last[2]})
}
func (st tombRecord) beetleDeath(n *npc, slot int, now time.Time) (tombRecord, bool) {
	b := &st.Second
	if b.Round == 0 || b.Ready || b.Dead&(1<<slot) != 0 {
		return st, false
	}
	b.Dead |= 1 << slot
	if b.Dead == allBeetles {
		at := n.location()
		b.Last = [3]int32{at.x, at.y, at.z}
		// Skip polls that would have seen a living opponent.
		if ms := now.UnixMilli(); ms > b.Check {
			b.Check += ((ms - b.Check + 4999) / 5000) * 5000
		}
	}
	return st, true
}

func (st tombRecord) poll(now time.Time, repeat func() bool) (tombRecord, bool) {
	b := &st.Second
	if b.Round == 0 || b.Ready || b.Dead != allBeetles || now.UnixMilli() < b.Check {
		return st, false
	}
	if repeat() {
		*b = tombSecond{GateUntil: b.GateUntil, Round: b.Round + 1, Check: now.Add(5 * time.Second).UnixMilli()}
	} else {
		b.Ready = true
	}
	return st, true
}

func (s *play) checkBeetles(r *tombRoom, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !now.Before(r.until) {
		return nil
	}
	if w := r.state.Late; w.Started[3] > 0 && w.Victim == [3]int32{} && now.UnixMilli() >= w.Started[3]+1000 && !now.Before(r.fleeAt) && s.game.geo != nil {
		r.fleeAt = now.Add(3 * time.Second)
		for _, n := range r.lateMobs[3] {
			if n == nil || n.data.ID != 18150 {
				continue
			}
			from := n.location()
			to := point{n.point.x + rand.Int32N(801) - 400, n.point.y + rand.Int32N(801) - 400, n.point.z}
			if distance3(from, n.point) < 600 && r.zone.includes(to) && !s.game.dwarves.blocksTomb(r, from, to, now) && s.game.geo.canMoveToTarget(from, to, geoPolicy{avoidObstructed: true}) {
				n.moved.Store(&to)
			}
			break
		}
	}
	if w := r.state.Late; w.Wave == 5 && w.Started[5] != 0 && w.Dead[5] == (1<<35)-1 && w.FifthCheck != 0 && now.UnixMilli() >= w.FifthCheck {
		next := r.state
		next.Late.Wave = 6
		next.Late.Started[6] = now.UnixMilli()
		return s.persistTomb(r, next, now, nil)
	}
	next, ok := r.state.poll(now, func() bool { return rand.IntN(2) == 0 })
	if !ok {
		return nil
	}
	if err := s.persistTomb(r, next, now, nil); err != nil {
		return err
	}
	return nil
}

// Under both r.mu and the temporary NPC lock. Never re-use a pointer
// from a previous wave, including when a late hit was already queued.
func (g *Game) syncSecond(r *tombRoom, spawn func(int32, point, int32) *npc) {
	b := r.state.Second
	if b.Round == 0 {
		if r.box == nil {
			heading := int32(32768)
			if r.hall >= 2 {
				heading = 49152
			}
			r.box = spawn(31468, tombSecondBoxes[r.hall], heading)
		}
		return
	}
	if r.spawnRound != b.Round {
		for i, n := range r.beetles {
			delete(g.spirits.live, n)
			r.beetles[i] = nil
		}
		r.spawnRound = b.Round
	}
	for i, v := range g.dwarves.secondRoom[r.hall] {
		if b.Dead&(1<<i) == 0 && r.beetles[i] == nil {
			r.beetles[i] = spawn(v.ID, v.at(), v.Heading)
		}
	}
	if b.Taken && r.key != nil {
		delete(g.spirits.live, r.key)
		r.key = nil
	} else if b.Ready && !b.Taken && r.key == nil {
		r.key = spawn(31467, point{b.Last[0], b.Last[1], b.Last[2]}, 0)
	}
}
