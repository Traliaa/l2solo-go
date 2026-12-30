package interlude

import (
	"math"
	"os"
	"time"
)

type bartzGrowth struct {
	members     map[int32]*bartzProgress
	lessonAfter time.Time
}

type bartzProgress struct {
	class, level, slot int32
	sp                 int32
	xp                 int64
	last               time.Time
	active             time.Duration
	streak             int
	setback            time.Time
	dead               bool
}

type bartzGrowthPlan struct {
	level                  int32 // lowest effective level, including the last published award
	streak                 int
	careful, rest, stalled bool
}

func (s *play) bartzGrowthEnabled() bool {
	if !s.worldBot || s.qaPilot || s.game.server.ID != 1 || os.Getenv("L2SOLO_BARTZ_GROWTH") != "1" || !s.ownsSessionCharacter() {
		return false
	}
	if r := s.actor.roster(); r != nil {
		for _, a := range r.members {
			if !a.mapBot {
				return false
			}
		}
	}
	return true
}

// FieldGrowth.prefer requires a current-grade weapon before raising difficulty.
func (s *play) growthArmed(level int32) bool {
	grade := supplyGrade(level)
	if level >= 20 && level < 40 {
		grade = "D"
	}
	for _, v := range s.bag() {
		if v.EquippedSlot == 7 && wearableGrade(v.def.grade, level) {
			return shotGrade[v.def.grade] >= shotGrade[grade]
		}
	}
	return false
}

// FieldGrowth.watch at the ordinary two-second Bartz cadence. Track elapsed
// active time rather than counting CT0 pulses, which run much more often.
func (t *huntingParty) bartzWatchGrowth(now time.Time, paused bool) bartzGrowthPlan {
	g := &t.growth
	changed := len(g.members) != len(t.members)
	for _, s := range t.members {
		if !s.bartzGrowthEnabled() || s.actor.match.Load() != nil {
			*g = bartzGrowth{}
			return bartzGrowthPlan{}
		}
		changed = changed || g.members[s.selected.ObjectID] == nil
	}
	if changed {
		*g = bartzGrowth{members: make(map[int32]*bartzProgress, len(t.members))}
	}
	plan := bartzGrowthPlan{level: maximumPlayerLevel - 1, streak: 15}
	limit := 66 * time.Second
	if len(t.members) > 1 {
		limit = 100 * time.Second
	}
	paused = paused || t.trip != nil
	for _, s := range t.members {
		b := s.base()
		mage := bartzMage(classFamily(s.selected.ClassID)) || fieldRole(s) == 2
		if s.health < .55*b.hp || mage && float64(s.mp) < .15*b.mp {
			plan.rest = true
		}
		if s.health < .80*b.hp || mage && float64(s.mp) < .45*b.mp {
			plan.careful = true
		}
		paused = paused || s.sitting || s.errand != nil || s.picking != 0 || s.shieldWalk != nil ||
			s.stall != nil || s.store != nil || s.bazaar.visit != nil || s.arrival != nil || s.controlled(now, false)
	}
	paused = paused || plan.rest
	for _, s := range t.members {
		c := s.selected
		level, xp := s.qaLevelXP()
		plan.level = min(plan.level, level)
		r := g.members[c.ObjectID]
		if r == nil || r.slot != s.activeSlot || r.class != c.ClassID || now.Before(r.last) {
			r = &bartzProgress{class: c.ClassID, slot: s.activeSlot, last: now, level: level, xp: xp, sp: c.Sp}
			g.members[c.ObjectID] = r
		}
		if !r.dead && s.health <= 0 {
			r.setback = now.Add(time.Minute)
		}
		r.dead = s.health <= 0
		switch {
		case level != r.level || xp < r.xp || r.dead || t.trip != nil || now.Sub(r.last) > 16*time.Second:
			r.active, r.streak = 0, 0
		case xp > r.xp:
			r.active = 0
			if !paused {
				r.streak = min(15, r.streak+1)
			}
		case !paused && level < maximumPlayerLevel-1 && len(s.pending) == 0 && len(s.move.path) == 0 && len(s.move.remaining) == 0:
			r.active += now.Sub(r.last)
		}
		// Wake the normal course planner once. It still chooses quests first,
		// finds a real teacher and sends RequestAcquireSkill at the NPC.
		if !paused && t.campus != nil && (level > r.level || c.Sp > r.sp) && now.Before(t.nextCourse) &&
			!now.Before(g.lessonAfter) && s.nextLesson().ID != 0 && !t.underAttack() {
			t.nextCourse = now
			g.lessonAfter = now.Add(time.Minute)
		}
		r.last, r.level, r.xp, r.sp = now, level, xp, c.Sp
		plan.careful = plan.careful || now.Before(r.setback)
		plan.stalled = plan.stalled || !paused && r.active >= limit
		plan.streak = min(plan.streak, r.streak)
		if plan.streak >= 5 && !s.growthArmed(level) {
			plan.streak = 0
		}
	}
	if t.trip != nil {
		return bartzGrowthPlan{}
	}
	return plan
}

func (t *huntingParty) bartzRetryField(now time.Time) {
	if t.campus == nil || len(t.campus.grounds) == 0 || t.underAttack() {
		return
	}
	for _, s := range t.members {
		if !s.partyReady(now) || len(s.move.path) > 0 || len(s.move.remaining) > 0 || s.auto != nil || s.closingOn != nil {
			return
		}
	}
	t.bartzStalledField(now)
	for _, r := range t.growth.members {
		r.streak, r.active = 0, 0
		r.setback = now.Add(time.Minute)
	}
}

// Rank only neutral pulls that already passed CT0's level, claim and
// distance checks. Rescue and assist ranks are independent of this cost.
func (p bartzGrowthPlan) cost(n *npc, distance float64) float64 {
	if p.level == 0 || !huntSpawn(n) {
		return distance
	}
	if p.careful || p.stalled {
		return distance + 400*math.Abs(float64(n.data.Level-max(1, p.level-1)))
	}
	if p.streak < 5 {
		return distance
	}
	want := p.level
	if p.streak >= 10 && want < maximumPlayerLevel-1 {
		want++
	}
	return distance + 160*math.Abs(float64(n.data.Level-want)) - min(180., 25*math.Log1p(float64(n.data.Reward.XP)))
}

// Only implemented combat upgrades and real passive effects from available().
func (s *play) bartzGrowthLesson(v skillLearn) bool {
	if v.Def.Mode == "P" && (len(v.Def.passive) > 0 || v.ID == 150 && v.Def.Bonus > 1 || v.ID == 294 && v.Def.Bonus > 0) {
		return true
	}
	w := v.Def.Attack
	if w == nil || w.id != v.ID || w.rank != v.Level || w.cost <= 0 || w.hit <= 0 || w.power <= 0 ||
		w.initial < 0 || w.reach <= 0 || w.reuse <= 0 || w.aura || w.area != 0 || os.Getenv("L2SOLO_BARTZ_COMBAT") != "1" {
		return false
	}
	switch v.ID {
	case 19, 101:
		return s.bag().hasBow()
	case 1172, 1230, 1235, 1239, 1148, 1234, 1245, 1175, 1178:
		return bartzMage(classFamily(s.selected.ClassID))
	}
	return false
}
