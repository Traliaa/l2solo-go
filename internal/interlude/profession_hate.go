package interlude

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"time"
)

func undeadArea(id int32) bool { return id == 97 || id == 107 }
func hateAura(id int32) bool {
	return id == 368 || physicalArea(id) || undeadArea(id) || id == 18 || id == 286 || id == 116 || id == 404 || id == 437
}

func (d skillDefinition) bindHate(w *attackSkill, p map[*int32]string) error {
	bad := fmt.Errorf("unexpected threat skill %d", d.ID)
	target := "AURA"
	if singleHold(d.ID) {
		target = "ONE"
		if d.Conditions.Using.Kind != "" || d.RawPower != "" || d.AreaRange != "" || d.RawCool != "" || d.Lifetime != "15" || d.Priority != "1" || d.Activation != "60" || d.LevelBonus != "2" {
			return bad
		}
	}
	if rangedArea(d.ID) {
		target = "AREA"
	}
	if d.ID == 245 {
		target = "FRONT_AREA"
	}
	if undeadArea(d.ID) {
		if d.Conditions.Target.Race != "UNDEAD" || d.RawRange != "" || d.AffectLimit != "10-10" {
			return bad
		}
		target = "AREA"
		w.minTargets, w.extraTargets = 10, 10
	}
	if d.TargetKind != target || d.MagicKind != "" || d.Reagent != "" || d.EffectPoints == "" {
		return bad
	}
	if physicalArea(d.ID) {
		return d.bindPhysicalArea(w, p)
	}
	if d.ID == 18 {
		if d.Mode != "A2" || d.Group != "TARGET_LOCK" || len(d.Effects) != 2 || d.Effects[0].Name != "TargetMe" || d.Effects[0].Chance != "60" || d.Effects[1].Name != "GetAgro" || d.Effects[1].Chance != "60" {
			return bad
		}
		p[&w.activation] = d.Effects[1].Chance
	} else if d.ID != 286 {
		if d.Mode != "A2" || d.Debuff != "true" || d.Property != "MEN" || len(d.Effects) == 0 {
			return bad
		}
		c := &npcCurse{group: d.Group}
		w.curse = c
		p[&w.activation] = d.Activation
		p[&w.levelBonus] = d.LevelBonus
		p[&c.priority] = d.Priority
		p[&w.magicLevel] = d.RawMagic
		secs, err := d.scalar(d.Lifetime)
		if err != nil || secs > 120 {
			return bad
		}
		c.life = time.Duration(secs) * time.Second
		e := d.Effects[0]
		switch d.ID {
		case 97, 116:
			if d.Group != "PA_DOWN" || len(d.Effects) != 1 || e.Name != "Debuff" || len(e.Mul) != 1 || e.Mul[0].Stat != "pAtk" || e.Mul[0].Raw != "0.77" {
				return bad
			}
			c.value = .77
		case 107, 402, 403, 404:
			group := "ROOT_PHYSICALLY"
			if d.ID == 107 {
				group = "ROOT_MAGICALLY"
			}
			if d.Group != group || d.Trait != "HOLD" || len(d.Effects) != 2 || e.Name != "Root" || d.Effects[1].Name != "DefenceTrait" || d.Effects[1].ResistHold != "100" {
				return bad
			}
			c.blocksTrait = true
		case 437:
			if d.Group != "SILENCE_ALL" || d.Trait != "DERANGEMENT" || len(d.Effects) != 2 || e.Name != "Mute" || d.Effects[1].Name != "PhysicalMute" {
				return bad
			}
			p[&w.cool] = d.RawCool
		}
	} else if d.Mode != "A1" || len(d.Effects) != 0 {
		return bad
	}
	if w.curse == nil {
		delete(p, &w.magicLevel)
	}
	delete(p, &w.power)
	if singleHold(d.ID) {
		p[&w.escape], p[&w.hate] = d.RawEffectRange, d.EffectPoints
		w.trait = d.Trait
		return nil
	}
	delete(p, &w.reach)
	w.aura = true
	w.element = -1
	p[&w.area] = d.AreaRange
	p[&w.escape] = d.AreaRange
	p[&w.hate] = d.EffectPoints
	return nil
}

func (s *play) castHateAura(now time.Time, t template, w *attackSkill) error {
	if t.pSpeed <= 0 || s.mount != 0 || (physicalArea(w.id) || w.id == 368) && !s.canUsePhysical(now, w) {
		return s.send(packet{37})
	}
	hit := max(500, int32(float64(w.hit+w.cool)/float64(t.pSpeed)*300))
	reuse := int32(float32(w.reuse) * (333 / float32(t.pSpeed)))
	s.startReuse(w.id, w.rank, now, reuse)
	s.ready = now.Add(time.Duration(hit) * time.Millisecond)
	s.pending = []impact{{spell: w, launch: true, at: s.ready.Add(-400 * time.Millisecond), checkSight: hit > 550, targets: s.spellTargets(nil, w, now, rand.IntN)}}
	if (w.id == 367 || w.id == 368) && s.seat != nil {
		s.pending[0].recipient = s.vengeanceTarget(w)
	}
	p, id := position(s.selected), s.selected.ObjectID
	return s.send(packet{0x48}.ints(id, id, w.id, w.rank, hit, reuse, p.x, p.y, p.z, 0, p.x, p.y, p.z))
}

// AttackableAI adds one only for a new attacker. Creature.onMagicHitTimer
// applies the negative effectPoint independently of the two chance rolls.
func (s *play) hateImpact(n *npc, w *attackSkill, now time.Time, roll func(int) int) {
	if s.actor == nil {
		return
	}
	attr := 1.
	if w.id == 223 {
		power := s.attackPower(w)
		attr = n.elementBonus(&power, now)
	} else if w.id == 367 {
		attr = s.spellAttribute(n, w, now)
	}
	n.mu.Lock()
	if n.hp <= 0 || n.resolving {
		n.mu.Unlock()
		return
	}
	if w.id == 223 {
		attr *= n.debuffScale(now)
	}
	if w.curse != nil && (w.curse.group != "STUN" || n.raid == nil) && float64(roll(100)) < w.elementChance(n.data, s.game.mods, 0, 1, attr) {
		n.setCurse(now, w.curse, position(s.selected), s.game.geo)
		if w.curse.group == "STUN" || w.id == 367 {
			n.interruptAction()
			n.travel = 0
			n.step = now
		}
	}
	assist := false
	if (w.id == 18 || w.id == 28) && !n.stone(now) {
		targetMe := roll(100) < int(w.activation)
		assist = roll(100) < int(w.activation)
		if targetMe || assist {
			n.attackIntention(s.actor, now)
		}
	}
	s.addSkillHate(n, w)
	n.mu.Unlock()
	defer s.factionCall(n, s.actor)
	// GetAgro uses the affected NPC's clanHelpRange, not the player range.
	if !assist || len(n.data.AI.Clans) == 0 {
		return
	}
	for _, ally := range s.visible {
		if ally == nil || ally == n || !ally.monster() || ally.castleTower || ally.castleGuard && !s.guardHostile(ally) || ally.dwarfOwner != 0 && ally.dwarfOwner != s.actor.id || !alliedGuards(n, ally) || distance3(n.location(), ally.location()) > float64(n.data.AI.HelpRange) {
			continue
		}
		ally.mu.Lock()
		ally.tickCurses(now)
		if ally.hp > 0 && !ally.resolving && !ally.stone(now) && !ally.rooted() && ally.curses["STUN"].npcCurse == nil && ally.curses["SLEEP"].npcCurse == nil && ally.curses["PARALYZE"].npcCurse == nil {
			if ally.castleGuard {
				ally.guardAggro(guardFocus{owner: s.actor}, 1, 200)
			} else {
				if ally.hate == nil {
					ally.hate = map[*participant]int64{}
				}
				if ally.damage == nil {
					ally.damage = map[*participant]int64{}
				}
				ally.hate[s.actor] += 200
				ally.damage[s.actor]++
				ally.attackIntention(s.actor, now)
			}
		}
		ally.mu.Unlock()
	}
}

// Caller holds n.mu. CreatureAI.onIntentionAttack stops following and
// synchronously calls AttackableAI.thinkAttack. That selects getMostHated
// before attacking. Only playable targets get a TargetMe lock. Never move a
// pending swing to a new victim or manufacture extra hate for the caster.
func (n *npc) attackIntention(a *participant, now time.Time) {
	if n.castleGuard || n.fleeOnce != nil || n.magic != nil && (n.magic.target != nil || len(n.magic.targets) != 0) {
		return
	}
	for _, group := range []string{"TURN_FLEE", "STUN", "SLEEP", "PARALYZE"} {
		if now.Before(n.curses[group].until) {
			return
		}
	}
	if n.enemy() != a {
		n.running = false
		n.step = time.Time{}
		n.travel = 0
	}
}

// AttackableAI.onActionAttacked. A faction call is not a second attack
// and must neither cascade nor give the helper damage credit.
func (s *play) factionCall(n *npc, attacker *participant) {
	if n.raid != nil || n.castleGuard || len(n.data.AI.Clans) == 0 || s.game.geo == nil || attacker == nil {
		return
	}
	p := attacker.here.Load()
	if p == nil {
		return
	}
	radius := float64(n.data.AI.HelpRange + int32(n.data.Radius.Value))
	from := n.location()
	for _, other := range s.visible {
		if other == nil || other == n || other.raid != nil || other.castleTower || other.castleGuard || !other.monster() || other.dwarfOwner != n.dwarfOwner || !alliedGuards(n, other) || slices.Contains(other.data.AI.IgnoreClan, n.data.ID) {
			continue
		}
		to := other.location()
		if distance3(from, to) > radius || absDelta(to.z, p.z) > 600 || !s.game.geo.canSeeTarget(to, p.point) {
			continue
		}
		other.mu.Lock()
		if other.hp > 0 && !other.resolving && other.scriptedHate == 0 && other.victim == nil && other.casting == nil && (other.magic == nil || other.magic.target == nil && len(other.magic.targets) == 0) && other.enemy() == nil {
			other.provoke(attacker)
		}
		other.mu.Unlock()
	}
}

func (n *npc) rooted() bool {
	return n.curses["ROOT_MAGICALLY"].npcCurse != nil || n.curses["ROOT_PHYSICALLY"].npcCurse != nil
}

// Caller holds n.mu.
func (s *play) addSkillHate(n *npc, w *attackSkill) {
	if n.castleGuard {
		k := guardFocus{owner: s.actor}
		if _, ok := n.threats[k]; !ok {
			n.guardAggro(k, 0, 1)
		}
		n.guardAggro(k, 0, int64(w.hate))
	} else {
		if _, ok := n.hate[s.actor]; !ok {
			n.provoke(s.actor)
		}
		n.hate[s.actor] += int64(w.hate)
	}
}
