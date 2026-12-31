package interlude

import (
	"time"

	"l2solo/internal/interlude/profession"
)

// Explicit deselection and movement abort the current cast. The
// skill-specific cooldown already started and must survive the abort.
func (s *play) cancelPendingAction() {
	if len(s.pending) == 1 && s.pending[0].spell != nil && (s.pending[0].spell.id == 34 || s.pending[0].spell.id == 121) {
		s.ready = time.Time{}
	}
	s.pending = nil
}

// CT0 0.1.27 Bandage is a physical SELF dispel. It neither heals HP nor
// removes poison. Keep its threshold separate from magical cures.
func bandageRank(class int32, d skillDefinition) bool {
	w := d.Attack
	if d.ID != 34 || d.disabled || d.Mode != "A1" || d.TargetKind != "SELF" || d.MagicKind != "" ||
		w == nil || w.id != 34 || w.rank != d.DisplayLevel || w.rank < 1 || w.rank > 3 ||
		w.initial != 0 || w.cost <= 0 || w.hit <= 0 || w.reuse <= 0 || w.bleedLimit <= 0 {
		return false
	}
	if class >= 88 {
		class = int32(profession.Parent(int(class)))
	}
	switch class {
	case 45, 54, 56:
		return w.rank == 1
	case 46, 55, 57:
		return true
	}
	return false
}

func bandageLesson(class int32, v skillLearn) bool {
	return v.ID == 34 && v.NPC && !v.Auto && v.Cost > 0 && len(v.Books) == 0 &&
		v.Level == v.Def.DisplayLevel && bandageRank(class, v.Def) && v.Required == v.Def.Attack.magicLevel
}

func (s *play) qaBandageReady(now time.Time, t template, d skillDefinition) bool {
	if !s.qaPilot || !qaFirstLesson(t.class, 34) || !bandageRank(t.class, d) || t.level < d.Attack.magicLevel ||
		s.actor == nil || s.health <= 0 || t.pSpeed <= 0 || !finitePositive(t.mp) || len(s.pending) > 0 ||
		now.Before(s.ready) || now.Before(s.skillReuse[34]) || s.physicalMuted(now) {
		return false
	}
	w := t.castDefinition(d).Attack
	if float64(s.mp-w.cost) < t.mp*.25 {
		return false
	}
	hit := now.Add(time.Duration(fighterSelfMillis(w, t)) * time.Millisecond)
	for _, b := range s.boosts {
		if b.group == "BLEEDING" && b.priority <= w.bleedLimit && b.until.After(hit) {
			return true
		}
	}
	return false
}
