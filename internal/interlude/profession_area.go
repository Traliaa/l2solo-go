package interlude

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

func areaInstant(id int32) bool {
	return id == 1350 || id == 1351 || id == 1412 || id == 1105 || id == 1213 || id == 1273 || id == 1381 || id == 1344 || id == 1345
}

func (d skillDefinition) bindAreaInstant(w *attackSkill, p map[*int32]string) error {
	bad := fmt.Errorf("unexpected area effect %d", d.ID)
	if d.Mode != "A1" || len(d.Effects) != 1 || d.TargetKind != "ONE" && d.AffectLimit != "10-10" {
		return bad
	}
	e := d.Effects[0]
	delete(p, &w.power)
	switch d.ID {
	case 1412:
		if e.Name != "SkillTurning" || e.Chance != "50" {
			return bad
		}
		p[&w.activation] = e.Chance
	case 1350, 1351:
		slots := "ATTACK_TIME_DOWN;SPEED_UP"
		if d.ID == 1351 {
			slots = "MA_UP;CASTING_TIME_DOWN"
		}
		if e.Name != "DispelBySlotProbability" || e.Dispel != slots || e.Rate != "80" {
			return bad
		}
		w.dispelSlots = strings.Split(e.Dispel, ";")
		p[&w.activation] = e.Rate
	case 1105:
		if d.TargetKind != "ONE" || d.Trait != "" || d.Ranks != "18" || w.rank < 1 || w.rank > 18 || e.Name != "Confuse" || e.Chance != "20" || d.AreaRange != "" {
			return bad
		}
		p[&w.activation] = e.Chance
	case 1213:
		if e.Name != "Confuse" || e.Chance != "20" || d.Trait != "DERANGEMENT" {
			return bad
		}
		p[&w.activation] = e.Chance
	case 1273:
		if e.Name != "DeleteHate" || e.Chance != "50" || d.Trait != "DERANGEMENT" {
			return bad
		}
		p[&w.activation] = e.Chance
	case 1381:
		if e.Name != "RunAway" || e.Power != "30" || e.Chance != "20" || e.FearTime != "" || d.Trait != "DERANGEMENT" {
			return bad
		}
		p[&w.activation] = e.Power
	default:
		slots := "ATTACK_TIME_DOWN;SPEED_UP;IMPROVE_SPEED_AVOID_UP;IMPROVE_VAMPIRIC_HASTE"
		if d.ID == 1345 {
			slots = "MA_UP;CASTING_TIME_DOWN;IMPROVE_MA_MD_UP"
		}
		if e.Name != "DispelBySlotProbability" || e.Dispel != slots || e.Rate != "40" {
			return bad
		}
		w.dispelSlots = strings.Split(e.Dispel, ";")
		p[&w.activation] = e.Rate
	}
	return nil
}

// Caller holds n.mu. CT0 CancelReturn is off. Rolls are per slot.
func (s *play) instantArea(n *npc, w *attackSkill, now time.Time, roll func(int) int) {
	switch w.id {
	case 1105, 1213:
		if roll(100) < int(w.magicLevel+w.activation-n.data.Level+30-n.data.Stats.Int) {
			n.running = false
			n.step = now
			n.travel = 0
			n.confuseAttack(s.mirageTarget(n, roll), now)
		}
	case 1273:
		if roll(100) < int(w.magicLevel+w.activation-n.data.Level+30-n.data.Stats.Int) {
			n.attackTarget = 0
			n.scriptedHate = 0
			n.hate = nil
			n.damage = nil
			n.dragonHits = nil
			n.threats = nil
			n.setFocus(guardFocus{})
			n.running = false
		}
	case 1381:
		// RunAway reads power and time. The XML supplies chance instead of
		// time, so CreatureAI issues one move, with no scheduled FearTask.
		if roll(100) > int(w.activation) {
			return
		}
		if n.magic != nil && now.Add(200*time.Millisecond).Before(n.ready) {
			n.magic.target = nil
			n.magic.targets = nil
			n.ready = now
		}
		if n.casting != nil && now.Add(200*time.Millisecond).Before(n.casting.finish) {
			n.cancelGuardCast()
		}
		away := fearDestination(n.location(), position(s.selected), s.game.geo)
		if away != n.location() {
			n.fleeOnce = &away
			n.step = now
			n.travel = 0
		}
	default:
		if n.raid != nil {
			return
		}
		for _, slot := range w.dispelSlots {
			if roll(100) < int(w.activation) {
				delete(n.curses, slot)
			}
		}
	}
}

// Confuse.onStart sets ATTACK even for a visible creature with no hate.
// Store its object ID only. CreatureAI stops following on a target change;
// the next AI decision will validate the target against the hate list.
func (n *npc) confuseAttack(id int32, now time.Time) {
	if id == 0 || n.castleGuard || n.fleeOnce != nil || n.magic != nil && (n.magic.target != nil || len(n.magic.targets) > 0) {
		return
	}
	for _, group := range []string{"TURN_FLEE", "TURN_STONE", "STUN", "SLEEP", "PARALYZE"} {
		if now.Before(n.curses[group].until) {
			return
		}
	}
	if n.attackTarget != id {
		n.attackTarget = id
		n.step = time.Time{}
	}
}

// Confuse samples visible creatures, including non-hostile NPCs. Never lock a
// second NPC while holding the affected creature's combat lock.
func (s *play) mirageTarget(n *npc, roll func(int) int) int32 {
	cell := cellID(n.location())
	var ids []int32
	add := func(id int32, p point) {
		if id > 0 && id != n.id && nearCell(cell, cellID(p)) {
			ids = append(ids, id)
		}
	}
	add(s.selected.ObjectID, position(s.selected))
	add(s.pet.id, s.pet.pos)
	for id, p := range s.peers {
		if v := p.view; v != nil {
			add(id, v.point)
			add(v.pet.id, v.pet.pos)
		}
	}
	for _, other := range s.visible {
		if other != nil {
			add(other.id, other.location())
		}
	}
	// A creature on the far edge can see a cell outside the caster's view.
	if cell != cellID(position(s.selected)) {
		s.game.npcs.near(cell, func(other *npc) {
			if !other.monster() {
				add(other.id, other.location())
			}
		})
		for _, other := range s.game.mobiles {
			add(other.id, other.location())
		}
	}
	if len(ids) == 0 {
		return 0
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	return ids[roll(len(ids))]
}
