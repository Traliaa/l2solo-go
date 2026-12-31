package interlude

import (
	"slices"
	"time"

	pr "l2solo/internal/interlude/profession"
)

// Attackable.doDie schedules OnAttackableKill independently of loot. Only
// the settled killing blow enters this session-local queue. The original
// object identifies the spawn even after its temporary registry entry goes.
type trialKill struct {
	due                             time.Time
	killer                          *participant
	session                         *career
	source                          *npc
	quest, flag                     int
	stage, class, slot, object, mob int32
	hp, pet, weapon                 int32
	spoiled                         bool
}

func delayedTrial(id int) bool {
	switch id {
	case 211, 212, 217, 218, 219, 220, 223, 226, 229:
		return true
	}
	return false
}

func (c *trialKill) valid(s *play) bool {
	return s.ownsSessionCharacter() && c.killer == s.actor && c.session == s.career &&
		c.class == s.selected.ClassID && c.slot == s.activeSlot && c.stage > 0 &&
		s.journal[c.quest] == c.stage && c.source.id == c.object && c.source.data.ID == c.mob
}

// updateLife skips a dead character. Read the committed award without
// changing vitals or consuming the next level-up notification.
func (c *trialKill) level(s *play) int32 {
	xp := s.selected.Xp
	if award := c.killer.progress.Load(); award != nil && award.Xp > xp {
		xp = award.Xp
	}
	return s.game.classes[c.class].atXP(xp).level
}

func (c *trialKill) bind(s *play, e *pr.Request) {
	e.Level = int(c.level(s))
	e.ScriptValue = c.flag
	// Zeruel checks the sword on attack. Herod and the unicorn check
	// the current right hand when the delayed kill actually runs.
	if c.quest == 229 {
		e.Weapon = int(c.weapon)
	}
}

// A kill may update an active trial, never turn it in or promote a player.
func (c *trialKill) permits(s *play, id int, before pr.Progress, after pr.Transition, promote int) bool {
	return delayedTrial(id) && c.quest == id && c.valid(s) && before.Stage == int(c.stage) &&
		promote == 0 && after.Foul == nil && after.Stage > 0 && after.XP == 0 && after.SP == 0
}

func (s *play) queueTrialKill(n *npc, id int, now time.Time, hp, pet int32, spoiled bool) {
	if !s.ownsSessionCharacter() || s.journal[id] <= 0 {
		return
	}
	due := now.Add(2500 * time.Millisecond)
	c := &trialKill{due: due, killer: s.actor, session: s.career, source: n, quest: id,
		stage: s.journal[id], class: s.selected.ClassID, slot: s.activeSlot,
		object: n.id, mob: n.data.ID, hp: hp, pet: pet, spoiled: spoiled}
	if warsmithTrial(int32(id)) {
		if !warsmithTarget(int32(id), c.mob) || !dwarfClass(int32(id), c.class) {
			return
		}
	} else {
		if !delayedTrial(id) || s.career == nil {
			return
		}
		q := s.game.careers.rules[id]
		if q == nil || !slices.Contains(q.AddKillId, int(c.mob)) ||
			slices.Contains(q.Summons, int(c.mob)) && !s.careerOwns(n, id, now) {
			return
		}
		c.flag = s.career.flags[n]
		if id == 229 {
			c.weapon = s.dutyHand()
		}
	}
	// A single death can serve two quests. Respawn clears battle, so two
	// deaths of the same spawn can both be pending even at the same tick.
	mask := uint32(1) << (id - 211)
	n.mu.Lock()
	if n.hp != 0 || n.trialCredits&mask != 0 {
		n.mu.Unlock()
		return
	}
	n.trialCredits |= mask
	n.mu.Unlock()
	s.trialKills = append(s.trialKills, c)
}

// A freshly accepted trial can reuse the same stage as an abandoned one.
func (s *play) cancelTrialKills(id int) {
	s.trialKills = slices.DeleteFunc(s.trialKills, func(c *trialKill) bool { return c.quest == id })
}

func (s *play) nextTrialKill(now time.Time) *trialKill {
	for len(s.trialKills) > 0 {
		c := s.trialKills[0]
		if now.Before(c.due) {
			break
		}
		// Consume before calling the transaction, including on an uncertain
		// commit. A later tick must never replay it.
		s.trialKills[0] = nil
		s.trialKills = s.trialKills[1:]
		if c.valid(s) {
			return c
		}
	}
	return nil
}

func (s *play) trialKillTick(now time.Time) error {
	for c := s.nextTrialKill(now); c != nil; c = s.nextTrialKill(now) {
		if warsmithTrial(int32(c.quest)) {
			if err := s.runDwarfCredit(c); err != nil {
				return err
			}
			continue
		}
		e := pr.Request{Kind: "onKill", HP: float64(c.hp), MaxHP: float64(c.source.maxHP), Pet: c.pet > 0, Summon: int(c.pet)}
		if err := s.applyCareerTrial(c.quest, c.source, e, now, c); err != nil {
			return err
		}
	}
	return nil
}
