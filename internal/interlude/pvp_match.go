// Server-authorized pairs only. Each connection owns its inventory and vitals.
package interlude

import (
	"fmt"
	"math/rand/v2"
	"os"
	"strconv"
	"time"
)

// A fresh handle per match prevents stale hits and delayed end events from
// affecting a later match, including one between the same two characters.
type matchSeat struct {
	deferred *deferredReaction // only accessed by the owning session
	defeated bool              // written by the owning session only
	olympiad bool
	practice bool
	opponent *participant
	limit    int32
	hits     chan matchHit
}
type matchHit struct {
	enemy      *enemyHit
	cpPercent  int32
	touchDeath *attackSkill
	control    controlHit
	lethal     lethalResult
	attempt    *physicalAttempt
	twice      bool
	debuff     *attackSkill
	damage     int32
	animation  packet
}

func olympiadLimit() (int32, error) {
	raw := os.Getenv("CT0_OLYMPIAD_ENCHANT_LIMIT")
	if raw == "" {
		return -1, nil // Olympiad.ini 0.1.27
	}
	n, e := strconv.ParseInt(raw, 10, 32)
	if e != nil || n < -1 {
		return 0, fmt.Errorf("invalid CT0_OLYMPIAD_ENCHANT_LIMIT")
	}
	return int32(n), nil
}

// BeginPvP is the server match controller's admission hook. It does not enroll
// players by proximity or trust a client-supplied mode. Call the returned
// function on match completion. Disconnect and defeat also close the pair.
func (g *Game) BeginPvP(first, second int32, olympiad bool) (func(), error) {
	if first <= 0 || second <= 0 || first == second {
		return nil, errRefused
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	var a, b *participant
	for actor := range g.chat {
		switch actor.id {
		case first:
			a = actor
		case second:
			b = actor
		}
	}
	return g.beginPairLocked(a, b, olympiad, false)
}
func (g *Game) beginPairLocked(a, b *participant, olympiad, practice bool) (func(), error) {
	if a == nil || b == nil || a == b || a.match.Load() != nil || b.match.Load() != nil {
		return nil, errRefused
	}
	for _, actor := range []*participant{a, b} {
		v := actor.view.Load()
		if v == nil || v.dead || v.shop != nil {
			return nil, errRefused
		}
	}
	limit := int32(-1)
	if olympiad {
		limit = g.olympiadLimit
	}
	seat := &matchSeat{olympiad: olympiad, practice: practice, opponent: b, limit: limit, hits: make(chan matchHit, 8)}
	a.request, b.request = practiceRequest{}, practiceRequest{}
	a.match.Store(seat)
	b.match.Store(&matchSeat{olympiad: olympiad, practice: practice, opponent: a, limit: limit, hits: make(chan matchHit, 8)})
	return func() { g.mu.Lock(); defer g.mu.Unlock(); g.endMatchLocked(a, seat) }, nil
}
func (g *Game) endMatchLocked(a *participant, seat *matchSeat) {
	if seat == nil || a.match.Load() != seat {
		return
	}
	a.match.Store(nil)
	seat.opponent.match.Store(nil)
}

func (s *play) effectiveEnchant(character, level int32) int32 {
	if s.seat != nil && s.seat.limit >= 0 && s.actor != nil && s.actor.id == character {
		return min(level, s.seat.limit)
	}
	return level
}

// FuncEnchant caps the numeric contribution, not the persisted level, glow,
// ON_ENCHANT_4 or the +6 armor set check. Always rebuild from immutable stats.
func (s *play) syncMatch() error {
	if s.actor == nil {
		return nil
	}
	next := s.actor.match.Load()
	if next == s.seat {
		return nil
	}
	if s.seat != nil && s.seat.olympiad && s.energy.level > 0 {
		s.energy = chargeState{}
		if err := s.send(s.penaltyStatus()); err != nil {
			return err
		}
	}
	s.seat = next
	s.matchCP = 0
	if next != nil {
		t, _, _ := s.attributes()
		s.matchCP = int32(t.cp)
	}
	s.enchantObject = 0
	b := s.bag()
	for i := range b {
		v := &b[i]
		if v.EnchantLevel > 0 {
			v.def = s.game.defs[v.ItemID].enchanted(s.effectiveEnchant(v.CharacterID, v.EnchantLevel))
		}
	}
	s.publishPeer()
	return s.send(s.info())
}

func (s *play) matchTick() error { return s.matchTickAt(time.Now()) }
func (s *play) matchTickAt(now time.Time) error {
	if err := s.syncMatch(); err != nil || s.seat == nil {
		return err
	}
	seat := s.seat
	if s.health <= 0 || s.stall != nil {
		s.game.mu.Lock()
		s.game.endMatchLocked(s.actor, seat)
		s.game.mu.Unlock()
		return s.syncMatch()
	}
	for {
		if !seat.flushReaction() {
			return nil
		}
		select {
		case h := <-seat.hits:
			if s.actor.match.Load() != seat {
				return s.syncMatch()
			}
			if len(h.animation) > 0 {
				if err := s.send(h.animation); err != nil {
					return err
				}
			}
			if s.actor.match.Load() != seat {
				return s.syncMatch()
			}
			if h.enemy != nil {
				if err := s.receiveEnemy(*h.enemy, now, rand.Float64()); err != nil {
					return err
				}
				continue
			}
			if s.invincible(now) {
				continue
			}
			if h.cpPercent > 0 {
				if err := s.applyWrath(h.cpPercent, now, rand.Int32N); err != nil {
					return err
				}
				continue
			}
			if h.damage > 0 {
				delete(s.boosts, 441)
			}
			if err := s.reactToMatch(&h, rand.Int32N); err != nil {
				return err
			}
			if h.damage > 0 {
				s.triggerMirage(seat.opponent, now, rand.IntN)
			}
			if h.control != (controlHit{}) {
				if err := s.applyControl(h.control, seat.opponent); err != nil {
					return err
				}
			}
			if h.touchDeath != nil {
				if err := s.touchDeath(h.touchDeath, now, rand.Int32N); err != nil {
					return err
				}
			}
			if h.damage <= 0 && h.debuff == nil && h.lethal == noLethal {
				continue
			}
			hits := 1
			if h.twice {
				hits = 2
			}
			for range hits {
				absorbed := min(s.matchCP, max(0, h.damage))
				if h.attempt != nil && h.attempt.skill != nil && h.attempt.skill.id == 30 {
					absorbed = 0
				}
				s.matchCP -= absorbed
				s.health -= float64(max(0, h.damage) - absorbed)
				if s.health <= 0 {
					s.health = 1
					s.game.mu.Lock()
					if s.actor.match.Load() == seat {
						seat.defeated = true
					}
					s.game.endMatchLocked(s.actor, seat)
					s.game.mu.Unlock()
					return s.syncMatch()
				}
			}
			if h.lethal != noLethal {
				s.game.mu.Lock()
				if s.actor.match.Load() != seat {
					s.game.mu.Unlock()
					return s.syncMatch()
				}
				s.matchCP = 1
				if h.lethal == fullLethal {
					s.health = 1
				}
				s.game.notifyLocked(seat.opponent, h.lethal.notice(false))
				s.game.mu.Unlock()
				if err := s.send(h.lethal.notice(true)); err != nil {
					return err
				}
			}
			if h.damage > 0 && s.actor.match.Load() == seat {
				if out := s.farmRetaliate(seat.opponent, now); len(out) > 0 {
					if err := s.send(out...); err != nil {
						return err
					}
				}
			}
			if h.debuff != nil {
				if s.applyModifier(now, h.debuff.dotEffect(now)) {
					out := append(s.controlPackets(h.debuff.curse.group), s.effects(now))
					if err := s.send(out...); err != nil {
						return err
					}
				}
			}
			s.publishPeer()
			if err := s.send(s.info()); err != nil {
				return err
			}
		default:
			return nil
		}
	}
}
