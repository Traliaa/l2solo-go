//go:build localdev && botworldtest

package interlude

import (
	"math"
	"math/rand/v2"
	"slices"
	"time"

	pop "l2solo/internal/bots/population"
)

// BotPvpDefense and PvpAggression. Never arrange a fight or enroll a
// player. Only the server can authorize a pair. One roll per encounter.
type managedDuel struct {
	seat              *matchSeat
	checked, withdraw bool
}

func (d *managedDuel) retreat(hp, level float64, draw func() float64) bool {
	multiplier := 1 - (level-.5)*.8
	if level <= .5 {
		multiplier = 2 / (1 + level*2)
	}
	if !d.checked && hp <= max(.10, min(.60, .15*multiplier)) {
		d.checked = true
		// Reserved fixtures have neutral caution and resilience (0.5).
		d.withdraw = draw() < min(1, .5*multiplier)
	}
	return d.withdraw
}
func (w *localWorld) duels(p *botParty, now time.Time) (bool, error) {
	engaged := false
	for _, s := range p.members {
		d := &w.squad[s].duel
		seat := s.actor.match.Load()
		if seat != d.seat {
			*d = managedDuel{seat: seat}
		}
		if seat == nil {
			continue
		}
		engaged = true
		if s.health <= 0 || s.seat != seat || s.game.geo == nil || len(s.pending) > 0 || now.Before(s.ready) {
			continue
		}
		t := s.base()
		if d.retreat(float64(s.health)/max(1, float64(t.hp)), w.behavior.aggression, rand.Float64) {
			if s.auto != nil {
				if err := s.stopAttack(); err != nil {
					return true, err
				}
			}
			if v := seat.opponent.view.Load(); v != nil && len(s.move.path) == 0 {
				at := position(s.selected)
				if err := s.partyMove(now, point{2*at.x - v.x, 2*at.y - v.y, at.z}); err != nil {
					return true, err
				}
			}
			continue
		}
		peer := s.peers[seat.opponent.id]
		if peer.actor != seat.opponent {
			continue
		}
		if s.target != peer.actor.id {
			if err := s.selectPeer(peer); err != nil {
				return true, err
			}
		}
		if s.matchTarget(peer) != nil {
			if err := s.startMatchAttack(now, peer, t, nil); err != nil {
				return true, err
			}
		}
	}
	return engaged, nil
}

// KnowledgeLearning: one median per template level, measured from the
// current world's unscaled rewards. Incomplete grades stay unbiased.
func learningCurve(g *Game) [79]float64 {
	var out [79]float64
	var curve *experienceData
	for _, t := range g.classes {
		if t.curve != nil {
			curve = t.curve
			break
		}
	}
	if curve == nil {
		return out
	}
	rewards := map[int32][]float64{}
	seen := map[int32]bool{}
	for _, cell := range g.npcs {
		for _, n := range cell {
			if !ordinaryHuntMob(n) || seen[n.data.ID] || n.data.Reward.XP <= 0 {
				continue
			}
			seen[n.data.ID] = true
			rewards[n.data.Level] = append(rewards[n.data.Level], float64(n.data.Reward.XP))
		}
	}
	lo, previous := 1, 0.
	for _, end := range []int{20, 40, 52, 61, 76, 79} {
		total := 0.
		for level := lo; level < end; level++ {
			r := rewards[int32(level)]
			if len(r) == 0 || level+1 >= len(curve.ToLevel) {
				return out
			}
			delta := curve.ToLevel[level+1] - curve.ToLevel[level]
			if delta <= 0 {
				return out
			}
			slices.Sort(r)
			total += float64(delta) / ((r[len(r)/2] + r[(len(r)-1)/2]) / 2)
		}
		previous = max(previous+1, math.Ceil(total*.25))
		for i := lo; i < end; i++ {
			out[i] = previous
		}
		lo = end
	}
	return out
}

func (b *managedBehavior) bias(id, level int32, spot int32) float64 {
	if !b.learn || level < 1 || level >= 79 || b.half[level] == 0 {
		return 1
	}
	return pop.SpotIncomeBias(id, spot, b.kills[id], b.half[level])
}
