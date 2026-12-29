package interlude

import (
	"log/slog"
	"time"
)

// Owned by the world loop. References are cleared with life on re-entry.
// One episode runs from assignment until the first accepted attack or loss.
type huntWatch struct {
	target         *npc
	assigned, idle time.Time
	started        bool
}

type huntWindow struct {
	since                                                    time.Time
	assembly, support, resting                               int
	ticks, assigned, started, immediate, late, lost          int
	moving, cooldown, casting, control, waiting, none, other int
	lostDead, lostLive                                       int
	longest, slowest                                         time.Duration
	actor, mob                                               int32
}

func (h *huntWindow) observe(p *huntingParty, now time.Time) {
	if h.since.IsZero() {
		h.since = now
	}
	for _, s := range p.members {
		n := p.focus
		if p.trip != nil {
			n = p.campMob
			if s == p.trip.actor {
				n = p.trip.target
				if p.trip.back || n == nil || !n.monster() {
					n = nil
				}
			}
		}
		h.sample(p, s, n, now)
	}
}

func (h *huntWindow) sample(p *huntingParty, s *play, n *npc, now time.Time) {
	h.ticks++
	w := &s.huntWatch
	busy := !s.inside || s.health <= 0 || s.stall != nil || s.store != nil || s.actor == nil || s.actor.match.Load() != nil || s.picking != 0 || s.bazaar.visit != nil
	if busy || n != nil && s.visible[n.id] != n {
		n = nil
	}
	if w.target != n {
		if w.target != nil && !w.started {
			h.lost++
			old := w.target
			old.mu.Lock()
			dead := old.hp <= 0
			old.mu.Unlock()
			if dead {
				h.lostDead++
			} else {
				h.lostLive++
			}
		}
		*w = huntWatch{target: n, assigned: now}
		if n != nil {
			h.assigned++
		}
	}
	if n != nil && !w.started {
		accepted := s.auto == n
		for _, hit := range s.pending {
			if hit.target == n {
				accepted = true
				break
			}
		}
		if accepted {
			w.started = true
			h.started++
			delay := now.Sub(w.assigned)
			h.slowest = max(h.slowest, delay)
			if delay == 0 {
				h.immediate++
			}
			if delay > time.Second {
				h.late++
			}
		}
	}
	// Classify once per bot tick. The idle clock never spans a legitimate wait.
	switch {
	case busy:
		h.other++
	case s.controlled(now, false):
		h.control++
	case s.shieldWalk != nil || len(s.pending) > 0 && (s.pending[0].heal != nil || s.pending[0].spell != nil && s.pending[0].spell.peerShield()):
		h.support++
	case len(s.pending) > 0:
		h.casting++
	case len(s.move.path) > 0 || len(s.move.remaining) > 0:
		h.moving++
	case now.Before(s.ready) || now.Before(s.bowReady) || now.Before(s.autoNext):
		h.cooldown++
	case p.waitingParty:
		h.assembly++
	case s.sitting || n == nil && p.resting:
		h.resting++
	case n == nil:
		h.none++
	case s.auto == n:
		h.other++
	default:
		h.waiting++
		if w.idle.IsZero() {
			w.idle = now
		}
		if elapsed := now.Sub(w.idle); elapsed > h.longest {
			h.longest = elapsed
			h.actor = s.actor.id
			h.mob = n.data.ID
		}
		return
	}
	w.idle = time.Time{}
}

// No inventory, chat or account data. Keep ongoing watches across windows.
func (h *huntWindow) report(world int32, now time.Time) {
	if h.since.IsZero() || now.Sub(h.since) < time.Minute {
		return
	}
	slog.Info("bot hunt window", "world", world, "window_ms", now.Sub(h.since).Milliseconds(),
		"bot_ticks", h.ticks, "assigned", h.assigned, "started", h.started, "same_tick", h.immediate,
		"over_1s", h.late, "max_start_ms", h.slowest.Milliseconds(), "lost_before_start", h.lost, "lost_dead", h.lostDead, "lost_live", h.lostLive,
		"assembly_ticks", h.assembly, "support_ticks", h.support, "rest_ticks", h.resting, "moving_ticks", h.moving, "action_ticks", h.casting, "cooldown_ticks", h.cooldown,
		"control_ticks", h.control, "no_target_ticks", h.none, "other_ticks", h.other,
		"idle_target_ticks", h.waiting, "max_idle_ms", h.longest.Milliseconds(), "actor_id", h.actor, "npc_id", h.mob)
	*h = huntWindow{}
}
