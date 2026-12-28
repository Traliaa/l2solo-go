// Adapted from CT0 DefenceTrait, EffectList and Formulas.calcEffectAbnormalTime.
// Only the BOW component of an already accepted NPC effect. See NOTICE.
package interlude

import (
	"fmt"
	"path/filepath"
	"strconv"
	"time"
)

type npcBowEffect struct {
	id, priority int32
	factor       float32
	duration     time.Duration
}

func readNPCBowEffect(dir string, id, rank int32) (npcBowEffect, error) {
	var e npcBowEffect
	switch id {
	case 4519, 4520, 5098:
	default:
		return e, fmt.Errorf("unsupported NPC bow effect %d", id)
	}
	lo := id / 100 * 100
	s, err := readBowSkill(filepath.Join(dir, "stats", "skills", fmt.Sprintf("%05d-%05d.xml", lo, lo+99)), id)
	if err != nil {
		return e, err
	}
	if id == 5098 {
		if rank < 1 || rank > 2 || s.Mode != "A2" || s.Levels != "2" || s.Abnormal != "SEIZURE_PENALTY" || s.Target != "NONE" || s.Priority != "#abnormalLevels" {
			return e, fmt.Errorf("invalid Capture Penalty rank %d", rank)
		}
		levels, err := s.table(s.Priority, 2)
		if err != nil {
			return e, err
		}
		level, err := strconv.ParseInt(levels[rank-1], 10, 32)
		if err != nil || level <= 0 {
			return e, fmt.Errorf("invalid Capture Penalty priority")
		}
		seconds, err := strconv.ParseInt(s.Seconds, 10, 32)
		if err != nil || seconds <= 0 {
			return e, fmt.Errorf("invalid Capture Penalty duration")
		}
		e.priority = int32(level)
		e.duration = time.Duration(seconds) * time.Second
	} else if rank != 1 || s.Mode != "T" || s.Target != "SELF" || s.Levels != "1" || s.Abnormal != "" {
		return e, fmt.Errorf("invalid boss toggle %d rank %d", id, rank)
	}
	for _, effect := range s.Effects {
		if effect.Name != "DefenceTrait" {
			continue
		}
		factor, err := bowFactor(effect.Bow)
		if err != nil || factor <= 0 || factor >= 2 || e.id != 0 {
			return npcBowEffect{}, fmt.Errorf("invalid DefenceTrait.BOW for skill %d", id)
		}
		e.id, e.factor = id, factor
	}
	if e.id == 0 {
		return e, fmt.Errorf("missing DefenceTrait.BOW for skill %d", id)
	}
	return e, nil
}

// The two toggles have no abnormal group, so only the same ID replaces
// them. Capture Penalty is the sole timed group and has two priorities.
type activeBowTraits struct {
	defence         float32
	factors         map[int32]float32
	captureUntil    time.Time
	capturePriority int32
}

func (a *activeBowTraits) remove(id int32) bool {
	f, found := a.factors[id]
	if !found {
		return false
	}
	// Java onExit divides the current float instead of reapplying passives.
	a.defence /= f
	delete(a.factors, id)
	if id == 5098 {
		a.captureUntil = time.Time{}
		a.capturePriority = 0
	}
	return true
}

func (a *activeBowTraits) expire(now time.Time) {
	if !a.captureUntil.IsZero() && !now.Before(a.captureUntil) {
		a.remove(5098)
	}
}

// Called after effect acceptance, never implicitly on spawn or on hit.
func (n *npc) startBowEffect(now time.Time, e npcBowEffect) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.hp <= 0 || n.resolving || e.id == 0 || e.factor <= 0 {
		return false
	}
	if n.bowEffects == nil {
		n.bowEffects = &activeBowTraits{defence: float32(1 + float64(n.data.bowDefence)), factors: make(map[int32]float32)}
	}
	a := n.bowEffects
	a.expire(now)
	if e.id == 5098 && e.priority < a.capturePriority {
		return false
	}
	a.remove(e.id)
	if e.id == 5098 {
		a.captureUntil = now.Add(e.duration)
		a.capturePriority = e.priority
	}
	a.factors[e.id] = e.factor
	a.defence *= e.factor
	return true
}

func (n *npc) stopBowEffect(now time.Time, id int32) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.bowEffects == nil {
		return false
	}
	n.bowEffects.expire(now)
	return n.bowEffects.remove(id)
}

// Resolve once at launch. An arrow in flight retains its announced damage.
func (n *npc) bowMultiplier(now time.Time) float64 {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.bowEffects == nil {
		return n.data.bowDefence.multiplier()
	}
	n.bowEffects.expire(now)
	return bowResistance(float64(n.bowEffects.defence) - 1).multiplier()
}
