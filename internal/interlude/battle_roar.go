package interlude

import (
	"math"
	"time"

	"l2solo/internal/interlude/profession"
)

func battleRoarRank(class int32, d skillDefinition) bool {
	w := d.Attack
	if class >= 88 {
		class = int32(profession.Parent(int(class)))
	}
	return d.ID == 121 && !d.disabled && d.Mode == "A2" && d.TargetKind == "SELF" && d.MagicKind == "" &&
		w != nil && w.id == 121 && w.rank == d.DisplayLevel && w.rank >= 1 && w.rank <= 6 &&
		(class == 45 && w.rank == 1 || class == 46) && w.initial == 0 && w.cost > 0 && w.hit > 0 && w.reuse > 0 &&
		w.roarPercent > 0 && w.modifier != nil && w.modifier.group == "MAX_HP_UP" && w.modifier.priority == w.rank
}

func (s *play) qaBattleRoarReady(now time.Time, t template, d skillDefinition) bool {
	if !s.qaPilot || !battleRoarRank(t.class, d) || t.level < d.Attack.magicLevel || s.actor == nil ||
		s.health <= 0 || s.health >= .55*t.hp || t.pSpeed <= 0 || !finitePositive(t.mp) || len(s.pending) > 0 ||
		now.Before(s.ready) || now.Before(s.skillReuse[121]) || s.physicalMuted(now) {
		return false
	}
	for _, h := range s.boosts {
		if h.group == "MAX_HP_UP" && now.Before(h.until) && h.priority >= d.DisplayLevel {
			return false
		}
	}
	return float64(s.mp-t.castDefinition(d).Attack.cost) >= .25*t.mp
}

// Skill.applyEffects runs instant HealPercent before EffectList installs
// MaxHp. The old maximum still applies, even when a stronger slot wins.
func (s *play) battleRoarHeal(w *attackSkill) {
	hp := math.Trunc(s.base().hp)
	capHP := hp
	if siegeGuard(s.boosts) {
		capHP = math.Trunc(hp * .7)
	}
	s.health += max(0, min(hp*float64(w.roarPercent)/100, capHP-s.health))
}
