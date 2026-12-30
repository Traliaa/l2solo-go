package interlude

import (
	"os"
	"testing"
)

// Optional inventory for scripts/ct0_skill_audit.py. This only inspects the
// existing pack. A bound definition is not proof of successful execution.
func auditSkillBindings(t *testing.T, p gamePack) {
	if os.Getenv("CT0_SKILL_AUDIT") != "1" {
		t.Skip("optional CT0 skill inventory")
	}
	s := play{game: &Game{gamePack: p}}
	for class := int32(0); class <= 118; class++ {
		tpl, ok := p.classes[class]
		if !ok {
			continue
		}
		emit := func(id, rank, level, cost int32, d skillDefinition) {
			kind := "special"
			switch {
			case d.ID != id || d.DisplayLevel != rank:
				kind = "unresolved"
			case d.Attack != nil:
				kind = "attack"
			case d.stance != nil:
				kind = "stance"
			case len(d.passive) > 0:
				kind = "passive"
			case d.Mode == "P":
				kind = "passive-special"
			}
			t.Logf("CT0_SKILLS %d %d %d %d %d %s", class, id, rank, level, cost, kind)
		}
		for _, d := range tpl.skills {
			emit(d.ID, d.DisplayLevel, 1, 0, d)
		}
		for _, u := range tpl.unlocks {
			emit(u.skill.ID, u.skill.DisplayLevel, u.level, 0, u.skill)
		}
		for _, v := range s.lessons(tpl, nil) {
			emit(v.ID, v.Level, v.Required, v.Cost, v.Def)
		}
	}
	t.Log("CT0_SKILLS end")
}
