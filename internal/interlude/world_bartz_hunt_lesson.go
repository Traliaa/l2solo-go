package interlude

import (
	"os"
	"time"
)

// HuntLesson is local to the solo hunter. Keep contextual priors private
// to this session too. No shared training data or background writes.
type huntLessons struct {
	owner   *participant
	pending *soloTrial
	typical [maximumPlayerLevel]float64
	rows    [21]raidEstimate
	prior   map[int]*[21]raidEstimate
}

type lessonChoice struct {
	owner   *participant
	book    *huntLessons
	context int
	level   int32
	xp      int64
	hp, mp  float64
}

type soloTrial struct {
	mob             *npc
	context, action int
	level           int32
	xp              int64
	hp, mp          float64
	start           time.Time
	resolving       bool
}

func (t *huntingParty) lessonHunter() *play {
	if len(t.members) != 1 || os.Getenv("L2SOLO_BARTZ_HUNT_LESSON") != "1" || t.trip != nil || t.raid.boss != nil || t.raid.travel != nil || t.raid.plan != nil {
		return nil
	}
	s := t.members[0]
	if !s.worldBot || s.qaPilot || s.localMapBot || s.game.server.ID != 1 || !s.ownsSessionCharacter() || !s.actor.mapBot ||
		s.actor.roster() != nil || s.actor.looters.Load() != nil || s.actor.pendingInvite.Load() || s.actor.match.Load() != nil ||
		s.seat != nil || s.inSiege(s.battlefield) || s.arrival != nil || s.errand != nil ||
		s.mount != 0 || s.store != nil || s.stall != nil || s.bazaar.visit != nil || s.fishingSession != nil {
		return nil
	}
	return s
}

func lessonMonster(n *npc) bool {
	return n != nil && n.id > 0 && n.data != nil && huntSpawn(n) && n.fieldOwner == 0 && n.control == nil && n.flagClan == 0 &&
		!n.mobileHire && !n.trialSummon && n.data.farm == nil && !n.destroyed.Load()
}

// Caller holds n.mu. Even a low positive entry means another participant
// is involved. Do not call enemy(), which mutates stale hate entries.
func lessonConflict(n *npc, a *participant) bool {
	if n.victim != nil && n.victim != a || n.rights.channel != nil || n.homePath != nil || n.scriptedHate > 0 {
		return true
	}
	for peer, value := range n.hate {
		if value > 0 && peer != a {
			return true
		}
	}
	for peer, value := range n.damage {
		if value > 0 && peer != a {
			return true
		}
	}
	return false
}

func freshLessonMonster(n *npc, now time.Time) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.hp > 0 && !n.resolving && !n.stone(now) && !lessonConflict(n, nil)
}

func (t *huntingParty) huntLessonChoice() lessonChoice {
	s := t.lessonHunter()
	if s == nil || s.health <= 0 {
		return lessonChoice{}
	}
	level, xp := s.qaLevelXP()
	if level < 1 || level >= maximumPlayerLevel || xp < 0 {
		return lessonChoice{}
	}
	b := s.base()
	style := 0
	if bartzMage(classFamily(s.selected.ClassID)) {
		style = 2
	}
	for _, v := range s.bag() {
		if v.EquippedSlot == 7 && v.def.bow && v.CharacterID == s.actor.id && v.Quantity == 1 {
			style = 1
			break
		}
	}
	hp, mp := s.health/max(1, b.hp), float64(s.mp)/max(1, b.mp)
	context := -1 - style*32 - int(level)/10
	if hp < .8 || mp < .4 {
		context -= 12
	}
	book := t.response.lessons
	if book != nil && book.owner != s.actor {
		book = nil
	}
	return lessonChoice{s.actor, book, context, level, xp, hp, mp}
}

func (c lessonChoice) cost(n *npc, d float64) float64 {
	if c.book == nil {
		return d
	}
	key := raidAction(n.data.Level-c.level, d)
	row := c.book.rows[key]
	var base float64
	if profile := c.book.prior[c.context]; profile != nil {
		p := profile[key]
		base = p.mean * float64(p.n) / float64(p.n+8)
	}
	value := (row.mean*float64(row.n) + base*6) / float64(row.n+6)
	return d - max(-430, min(430, 620*value))
}

func (t *huntingParty) beginHuntLesson(c lessonChoice, now time.Time) {
	n := t.focus
	if !lessonMonster(n) || t.members[0].visible[n.id] != n || t.claims[n] != nil && t.claims[n] != t || !freshLessonMonster(n, now) {
		return
	}
	book := c.book
	if book == nil {
		book = &huntLessons{owner: c.owner, prior: make(map[int]*[21]raidEstimate)}
		t.response.lessons = book
	}
	if book.pending != nil {
		return
	}
	d := distance3(position(t.members[0].selected), n.location())
	book.pending = &soloTrial{mob: n, context: c.context, action: raidAction(n.data.Level-c.level, d), level: c.level, xp: c.xp, hp: c.hp, mp: c.mp, start: now}
}

func (t *huntingParty) finishHuntLesson(now time.Time) {
	book := t.response.lessons
	s := t.lessonHunter()
	if s == nil || book.owner != s.actor {
		t.response.lessons = nil
		return
	}
	trial := book.pending
	if trial == nil {
		return
	}
	book.pending = nil
	n := trial.mob
	if now.Before(trial.start) || !lessonMonster(n) || s.visible[n.id] != n || t.focus != n && !trial.resolving {
		return
	}
	n.mu.Lock()
	conflict := lessonConflict(n, s.actor)
	alive, resolving := n.hp > 0, n.resolving
	hit, engaged := n.damage[s.actor] > 0, n.victim == s.actor || n.hate[s.actor] > 0
	n.mu.Unlock()
	if conflict {
		return
	}
	if resolving {
		trial.resolving = true
		book.pending = trial
		return
	}
	_, xp := s.qaLevelXP()
	elapsed := now.Sub(trial.start)
	value := -.55
	switch {
	case s.health <= 0:
		if !engaged && !(hit && s.target == n.id) {
			return
		}
		value = -1
	case !alive:
		if !hit || xp <= trial.xp {
			return
		}
		base, gain := book.typical[trial.level], float64(xp-trial.xp)
		ratio := 1.
		if base > 0 {
			ratio = min(2, gain/base)
			book.typical[trial.level] = base + .04*(min(3*base, gain)-base)
		} else {
			book.typical[trial.level] = gain
		}
		b := s.base()
		value = raidReward(false, elapsed.Seconds(), trial.hp-s.health/max(1, b.hp), trial.mp-float64(s.mp)/max(1, b.mp), ratio)
	case trial.resolving || xp != trial.xp || s.target != n.id:
		return
	case elapsed < 65*time.Second:
		book.pending = trial
		return
	}
	book.rows[trial.action].update(value)
	profile := book.prior[trial.context]
	if profile == nil {
		profile = new([21]raidEstimate)
		book.prior[trial.context] = profile
	}
	p := &profile[trial.action]
	p.n = min(96, p.n+1)
	p.mean += (value - p.mean) / float64(p.n)
}
