package interlude

import (
	"fmt"
	"path/filepath"
	"time"
)

func validateMirage(root string) error {
	var batch struct {
		Skills []skillDefinition `xml:"skill"`
	}
	if err := readDataXML(filepath.Join(root, "data/stats/skills/05100-05199.xml"), &batch); err != nil {
		return err
	}
	for _, d := range batch.Skills {
		if d.ID == 5144 && d.Mode == "A1" && d.TargetKind == "ONE" && d.RawMagic == "74" && d.Activation == "80" && d.Property == "DEX" && len(d.Effects) == 1 && d.Effects[0].Name == "TargetCancel" && d.Effects[0].Chance == "" {
			return nil
		}
	}
	return fmt.Errorf("missing or incompatible CT0 Mirage trigger 5144")
}

// TriggerSkillByDamageReceived tests > chance. The instant TargetCancel
// uses calcProbability with its own default chance of 100, not the DEX
// activation check for continuous effects.
func (s *play) triggerMirage(attacker *participant, now time.Time, roll func(int) int) {
	if attacker == nil || attacker == s.actor || !now.Before(s.boosts[445].until) {
		return
	}
	v := attacker.view.Load()
	if v == nil || v.dead || v.target != s.actor.id || v.level < 1 || v.level > 100 || roll(100) > 80 || roll(100) >= int(74+100-v.level+30-v.intel) {
		return
	}
	q := &attacker.shields
	q.mu.Lock()
	defer q.mu.Unlock()
	if v = attacker.view.Load(); v != nil && !v.dead && v.target == s.actor.id {
		q.pending = append(q.pending, shieldDelivery{mirage: s.actor.id})
	}
}
