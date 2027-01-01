package interlude

import (
	"strings"
	"time"
)

// Run the ordinary session tick, including visibility, signed-off rewards,
// party distribution and persisted drops. No synthetic combat or inventory.
func (t *huntingParty) pulse(now time.Time) error {
	if t.raid.boss != nil && !t.raidIntact(now) {
		if err := t.leaveBartzRaid(now); err != nil {
			return err
		}
	}
	paused := t.waitingParty || t.resting || t.raid.boss != nil || t.raid.travel != nil
	t.waitingParty, t.resting = false, false
	for _, s := range t.members {
		s.advance(now)
		if len(s.move.path) == 0 && len(s.move.remaining) > 0 {
			s.nextSegment(now)
		}
		if err := s.syncNPCs(); err != nil {
			return err
		}
		s.publicPartyBusy = t.trip != nil || t.raid.boss != nil || t.raid.mass != nil || t.raid.travel != nil || t.raid.plan != nil || t.raid.coalition != nil || t.raid.regroup != nil
		expiring := s.lastShadowMinute()
		if err := s.tick(now); err != nil {
			return err
		}
		// Re-evaluate the ordinary equipment and coupon routes before
		// pulling bare-handed during their normal 8-12 second polling gap.
		if expiring && s.dutyHand() == 0 {
			t.nextGear, t.nextCourse = time.Time{}, time.Time{}
		}
		if err := s.syncPeers(); err != nil {
			return err
		}
	}
	lead := t.members[0]
	if t.response.lessons != nil {
		t.finishHuntLesson(now)
	}
	for _, s := range t.members {
		if s.qaRestSeat {
			if busy, err := t.qaResumeRest(s, now); busy || err != nil {
				return err
			}
		}
	}
	if lead.qaPilot && len(t.members) == 1 && lead.selected != nil {
		// Defer decisions such as a level-40 free gate to the next tick
		// when the committed award has changed the effective level.
		level, xp := lead.qaLevelXP()
		if level >= 50 || xp > lead.selected.Xp && lead.health > 0 && level != lead.base().level {
			return nil
		}
	}
	for _, s := range t.members {
		if s.actor.match.Load() != nil {
			return nil
		}
	}
	if busy, err := t.marketPulse(now); busy || err != nil {
		return err
	}
	if !t.assemble(now) {
		t.waitingParty = true
		return nil
	}
	growth := t.bartzWatchGrowth(now, paused)

	for _, s := range t.members {
		if s.worldBot && s.health > 0 && !s.controlled(now, false) {
			if err := s.emergencyPotion(now, s.base().hp); err != nil {
				return err
			}
		}
	}
	if err := t.coverParty(now); err != nil {
		return err
	}
	for _, s := range t.members {
		if s.health <= 0 {
			if err := t.leaveBartzRaid(now); err != nil {
				return err
			}
			if err := t.recoverMember(now, s); err != nil {
				return err
			}
			// A pending resurrection also returns nil from recoverMember.
			if s.health > 0 {
				t.resetRestartedCourse(s)
			}
			return nil
		}
	}
	t.rescueID = 0
	if err := t.aid(now); err != nil {
		return err
	}
	for _, s := range t.members {
		if s.huntWalk.defense != nil {
			if busy, err := t.bartzFieldDefense(s, now); busy || err != nil {
				return err
			}
		}
	}
	if t.formation.journey != nil {
		if busy, err := t.deskGather(now); busy || err != nil {
			return err
		}
	}
	if busy, err := t.bartzRaidPulse(now); busy || err != nil {
		return err
	}
	spoil := lead.bartzSpoilEnabled()
	if spoil {
		if busy, err := t.bartzHarvest(now); busy || err != nil {
			return err
		}
	} else {
		for _, s := range t.members {
			if busy, err := s.harvest(now); busy || err != nil {
				return err
			}
		}
	}
	ordered := t.bartzOrderedAssist(now)
	if t.formation.offered && ordered == nil && t.offerIdle(now) {
		return nil
	}
	if (t.captain != nil || t.formation.captainGroup != nil) && t.captainWaiting(now, ordered) {
		t.waitingParty = true
		return nil
	}
	t.resumeErrand(now)
	if busy, err := t.qaPickupSupply(now); busy || err != nil {
		return err
	}
	if t.trip != nil {
		if busy, err := t.coursePulse(now); busy || err != nil {
			if err != nil {
				return err
			}
			return t.guardCamp(now)
		}
	}
	camp := t.bartzStay()
	if lead.huntWalk.farm != nil && ordered == nil && camp == nil {
		if err := t.bartzFarmContact(now); err != nil {
			return err
		}
	}
	allowed := t.allowed(t.focus, now)
	if ordered != nil && allowed && t.focus != ordered && t.priority(t.focus, now) == 1 {
		// Prefer a confirmed leader target over an uncommitted approach.
		// Never abort a launched attack or abandon a party under threat.
		allowed = t.bartzAttackUnderway()
	}
	blocked := allowed && t.response.stalled(t.focus, t.members, now)
	if blocked {
		if err := clearMissedMob(t.members, t.focus); err != nil {
			return err
		}
		t.nextField = time.Time{}
	}
	if blocked || !allowed {
		if t.formation.follow != nil {
			t.finishDeskFight(now)
		}
		t.focus = nil
		defending := false
		assist := t.playerPull()
		if ordered != nil {
			assist = ordered
		}
		for _, s := range t.members {
			if len(s.pending) > 0 {
				// The rest of the party can assist while the healer finishes a buff.
				if assist != nil && len(s.pending) == 1 && s.pending[0].spell != nil && s.pending[0].spell.peerShield() {
					continue
				}
				return nil
			}
			if s.auto != nil || s.closingOn != nil {
				if err := s.process(s.ctx, packet{0x37}.short(0)); err != nil {
					return err
				}
			}
			if s.picking != 0 {
				return nil
			}
			if s.health < .4*s.base().hp {
				// A wounded tank cannot cover itself through coverParty. Let
				// the regular threat filter run, without pulling fresh mobs.
				ordinary := !s.qaPilot && s.game.server.ID == 1
				soloPilot := s.qaPilot && len(t.members) == 1 && s.actor.roster() == nil
				defending = (ordinary || soloPilot) && s.worldBot && s.ownsCharacter() && t.trip == nil && t.underAttack()
				if !defending {
					t.resting = true
					return t.qaStartRest(s, now)
				}
			}
		}
		if !defending {
			if busy, err := t.bartzRegroup(now); busy || err != nil {
				return err
			}
			if ordered == nil && camp == nil && t.dispatchUnload(now) {
				_, err := t.coursePulse(now)
				return err
			}
			for _, s := range t.members {
				for id, d := range s.seen {
					if camp != nil && distance3(camp.anchor, d.point) > 900 {
						continue
					}
					if s.ownedHuntDrop(d) && s.canReceivePile(d) && distance3(position(s.selected), d.point) <= 800 && now.Sub(d.at) >= 500*time.Millisecond {
						// The pickup approach must start on the same clock as advance.
						return s.processAt(s.ctx, packet{4}.ints(id, 0, 0, 0).bytes(0), now)
					}
				}
			}
			if err := t.upgradeGear(now); err != nil {
				return err
			}
		}
		if t.formation.follow != nil && t.waitDeskFollow(now, assist != nil || camp != nil || defending) {
			return nil
		}
		follow := t.formation.follow
		gather, rest := t.bartzLeadCheck()
		rest = rest || growth.rest || defending
		apart := gather || t.scattered()
		if apart {
			if t.regroupUntil.IsZero() {
				t.regroupUntil = now.Add(30 * time.Second)
			}
		} else {
			t.regroupUntil = time.Time{}
			if follow == nil && !defending && camp == nil && ordered == nil {
				if !rest && assist == nil && lead.qaPilot {
					if busy, err := t.qaCrumaPulse(lead, now); busy || err != nil {
						return err
					}
				}
				if busy, err := t.coursePulse(now); busy || err != nil {
					if err != nil {
						return err
					}
					return t.guardCamp(now)
				}
			}
		}
		if follow == nil && !defending && camp == nil && ordered == nil {
			if growth.stalled && !apart && !rest && assist == nil {
				t.bartzRetryField(now)
			}
			t.chooseField(now)
		} else if camp != nil && lead.health < .65*lead.base().hp {
			rest = true
		}
		recovering := rest
		for _, s := range t.members {
			if s.arenaRecovery() || s.lastShadowMinute() {
				t.resting = true
				recovering = true
				break
			}
		}
		// Let the previous hit and level changes settle before committing
		// an entire party still on cooldown to another pull.
		available := false
		for _, s := range t.members {
			if !now.Before(s.ready) {
				available = true
				break
			}
		}
		if !available {
			return nil
		}
		best := 901.
		bestRank := 0
		lesson := t.huntLessonChoice()
		material := t.qaSmithMaterial()
		var spoilers bartzSpoilers
		if spoil {
			spoilers = t.bartzSpoilers(now)
		}
		for _, n := range lead.visible {
			rank := t.priority(n, now)
			if rank == 1 && t.claims[n] != nil && t.claims[n] != t {
				continue
			}
			if rank == 0 || t.response.avoid(n, now) || rank == 1 && (recovering || apart && now.Before(t.regroupUntil)) {
				continue
			}
			at := n.location()
			d := distance3(position(lead.selected), at)
			if d > 900 {
				continue
			}
			// Minimize the longest approach without delaying rescue attacks.
			if rank == 1 {
				if follow != nil && !follow.next(t, n, now) {
					continue
				}
				if growth.level > 0 && n.data.Level > growth.level+1 && n != assist {
					continue
				}
				for _, mate := range t.members[1:] {
					if mate.visible[n.id] == n {
						d = max(d, min(900., distance3(position(mate.selected), at)))
					}
				}
				if lesson.owner != nil && lessonMonster(n) {
					if !freshLessonMonster(n, now) {
						continue
					}
					d = lesson.cost(n, d)
				}
				d = growth.cost(n, d)
				if material != 0 && lead.qaSmithSource(t.campus, n, material, now) {
					d -= 150
				}
				if spoilers.pick(n) != nil {
					d -= 200
				}
			}
			rank = assistRank(rank, n, assist)
			if t.focus == nil || rank > bestRank || rank == bestRank && (n == ordered ||
				t.focus != ordered && (d < best || d == best && n.id < t.focus.id)) {
				bestRank, best, t.focus = rank, d, n
			}
		}
		if follow == nil && camp == nil && t.focus == nil && !recovering && !apart {
			t.focus = t.bartzPull(now)
			if t.focus != nil && growth.level > 0 && t.focus.data.Level > growth.level+1 {
				t.focus = nil
				t.response.pullRadius = 0
			}
			if t.focus != nil {
				bestRank = 1
			}
		} else {
			t.response.pullRadius = 0
		}
		if t.waitForPull(t.focus, bestRank, now) {
			t.focus = nil
			t.waitingParty = true
		} else {
			t.waitingParty = apart && now.Before(t.regroupUntil) && t.focus == nil
		}
		if material == 883 && bestRank == 1 && t.focus != nil {
			lead.qaStartRing(t.campus, t.focus, now)
		}
		t.response.begin(t.focus, t.members, now)
		if follow != nil {
			if t.focus == nil {
				t.waitingParty = true
				return nil
			}
			t.formation.follow = nil
		} else if t.formation.journey != nil && bestRank == 1 && t.focus != nil {
			t.startDeskFight(now)
		}
		if bestRank == 1 && t.focus != nil && lesson.owner != nil && t.trip == nil {
			t.beginHuntLesson(lesson, now)
		}
		// Check real threats before resting. Let distant members finish
		// regrouping even while somebody is recovering HP or MP.
		if rest && t.focus == nil {
			t.resting = true
			if !apart {
				return nil
			}
		}
		if camp == nil && t.campus != nil && !recovering {
			busy := t.waitingParty || t.focus != nil || len(lead.move.path) > 0 || len(lead.move.remaining) > 0 || apart && now.Before(t.regroupUntil)
			from := position(lead.selected)
			rescan := t.survey.scan(now, from, t.home, busy)
			// Known long respawns allow an early move. Keep the usual
			// scan interval for visibility gaps or short respawns.
			if !busy && !rescan && distance3(from, t.home) <= 900 && !now.Before(t.survey.checkDepletion) {
				t.survey.checkDepletion = now.Add(time.Second)
				if t.depleted(now) {
					t.survey.checkDepletion = now.Add(4 * time.Second)
					rescan = true
				}
			}
			if rescan {
				t.nextField = now
				t.chooseField(now)
			}
		}
	}
	if camp != nil && t.focus == nil {
		return t.holdBartzCamp(camp, now)
	}
	home := t.home
	if err := t.matchPace(now); err != nil {
		return err
	}
	hold := t.march(now)
	spacing := t.bartzSpacing(now, hold)
	var spoiler *play
	if spoil && t.focus != nil && t.priority(t.focus, now) == 1 {
		spoiler = t.bartzSpoilers(now).pick(t.focus)
	}
	for i, s := range t.members {
		if s.auto != nil || s.closingOn != nil || len(s.pending) > 0 || now.Before(s.ready) {
			continue
		}
		if hold > 0 && distance3(position(s.selected), home) < hold && s.partyIdle() {
			if len(s.move.path) > 0 || len(s.move.remaining) > 0 {
				if err := s.send(s.stopMoving()); err != nil {
					return err
				}
				s.huntWalk = huntWalk{}
			}
			t.waitingParty = true
			continue
		}
		if len(s.move.path) > 0 || len(s.move.remaining) > 0 {
			// A field click may still be taking us past a newly selected monster.
			// Never cancel pursuit, aid, pickup or a detour behind cover.
			n := t.focus
			if n == nil || s.visible[n.id] != n || !s.partyReady(now) || s.controlled(now, false) {
				continue
			}
			from, to := position(s.selected), n.location()
			if distance3(from, to) > 900 || !s.game.geo.huntSight(from, to) || !s.game.geo.canMoveToTarget(from, to, geoPolicy{}) {
				continue
			}
			if err := s.send(s.stopMoving()); err != nil {
				return err
			}
		}
		if n := t.focus; n != nil && s.visible[n.id] == n {
			if t.yieldDamage(s, n, now) || t.deskYield(s, n, now) {
				continue
			}
			if s == spoiler {
				if busy, err := s.markSpoil(now, n); err != nil {
					return err
				} else if busy {
					t.response.since = time.Time{}
					continue
				}
			}
			if err := s.engageMob(n, now); err != nil {
				return err
			}
			if huntBusy(n, []*play{s}, now) {
				t.response.since = time.Time{}
			}
			continue
		}
		if camp != nil || !t.formation.pullSince.IsZero() && distance3(position(s.selected), home) < 240 {
			continue
		}
		from := position(s.selected)
		dest := home
		if s != lead && (now.Before(t.regroupUntil) || distance3(from, position(lead.selected)) > 1200) {
			dest = position(lead.selected)
		}
		if s == lead && now.Before(t.regroupUntil) {
			continue
		}
		if dest == home {
			if spacing && i > 0 {
				if handled, err := t.spaceAtCamp(i, now); handled || err != nil {
					if err != nil {
						return err
					}
					continue
				}
			}
			dest = t.fieldSlot(i, dest)
		}
		if distance3(from, dest) < 90 && absDelta(from.z, dest.z) <= 64 {
			continue
		}
		if t.campus != nil {
			// A refused village gate must not win every field tick.
			// Reuse the bounded gate approach only on the outward leg.
			starter := t.campus.racial && t.fieldFound && t.fieldLevel > 0 && t.fieldLevel < 20 && t.trip == nil &&
				s.worldBot && !s.qaPilot && !s.localMapBot && s.game.server.ID == 1 && s.activeSlot == 0 &&
				strings.HasPrefix(s.user, "w1_starter_") && s.ownsCharacter() && s.base().level < 20
			gate, index := t.campus.courseGate(s, dest, now, starter)
			if s.qaPilot && t.qaAvoidField(now, gate) {
				continue
			}
			if gate == nil && dest == home && t.bartzArrival(s, farmArrival, dest, now) {
				continue
			}
			if err := s.walkViaCourseGate(dest, gate, index, now, starter && gate != nil); err != nil {
				return err
			}
			if len(t.members) == 1 && gate == nil && dest == t.home {
				t.rememberFarmLeg(s)
			}
			continue
		}
		if err := s.process(s.ctx, packet{1}.ints(dest.x, dest.y, dest.z, from.x, from.y, from.z, 1)); err != nil {
			return err
		}
	}
	return nil
}

// An interrupted delivery is now a ground object. Request the usual pickup
// instead of auto-crediting it or claiming another hunter's loot.
func (s *play) ownedHuntDrop(d *pile) bool {
	if d.owner != s.actor.id {
		return false
	}
	return !s.game.autoLoot || s.worldBot && !s.qaPilot && s.game.server.ID == 1 &&
		d.recovered && !d.raidDrop && d.token != "" && d.owner != 0
}

func (t *huntingParty) allowed(n *npc, now time.Time) bool { return t.priority(n, now) > 0 }

// When choosing a new fight, protect the guest first, then the trio.
// Never pull a monster fighting another party.
func (t *huntingParty) priority(n *npc, now time.Time) int {
	radius := 900.
	if n == t.focus {
		radius = max(radius, t.response.pullRadius)
	}
	return t.priorityWithin(n, now, radius)
}

func (t *huntingParty) priorityWithin(n *npc, now time.Time, radius float64) int {
	if n == nil || n.data == nil || n.data.Type != "Monster" || n.raid != nil || n.castleGuard || n.castleTower || n.dwarfOwner != 0 {
		return 0
	}
	lead := t.members[0]
	if lead.visible[n.id] != n || n.data.Level > lead.base().level+2 {
		return 0
	}
	camp := t.bartzStay()
	if camp == nil && distance2(n.location(), t.home) > radius || n.health(now, 0) <= 0 {
		return 0
	}
	n.mu.Lock()
	enemy := n.enemy()
	n.mu.Unlock()
	if camp != nil {
		// CT0's 900-unit local pull limit is stricter than PartyCamp.good.
		// Respond to nearby attackers even at the edge of camp.
		if enemy == nil && distance3(n.location(), camp.anchor) > 900 ||
			enemy != nil && distance3(n.location(), position(lead.selected)) > 900 {
			return 0
		}
	}
	if enemy == nil && lead.qaPilot && !huntSpawn(n) {
		return 0
	}
	if j := t.formation.journey; enemy == nil && j != nil && !j.accepts(n, lead, now) {
		return 0
	}
	if enemy == nil && t.fieldLevel > 0 && (n.data.Level > t.fieldLevel+1 || t.fieldFound && n.data.Level+3 < t.fieldLevel || n.data.Level+7 < t.fieldLevel) {
		return 0
	}
	return t.threatRank(enemy)
}

func (t *huntingParty) threatRank(enemy *participant) int {
	lead := t.members[0]
	if enemy == nil {
		return 1
	}
	if enemy == lead.actor {
		return 2
	}
	r := lead.actor.roster()
	if r == nil || enemy.roster() != r {
		return 0
	}
	for _, s := range t.members {
		if enemy == s.actor {
			return 2
		}
	}
	return 3
}

// A player asks in normal chat and still has to accept the server invitation.
func (s *play) trioChat(msg packet) {
	if !s.worldBot || len(msg) < 9 || msg[0] != 0x4a || s.health <= 0 {
		return
	}
	name, rest := readText(msg[9:], 32)
	text, tail := readText(rest, 105)
	channel := le.Uint32(msg[5:])
	status := channel == 3 && strings.EqualFold(strings.TrimSpace(text), s.selected.Name+", статус")
	if tail == nil || len(tail) != 0 || !status && (channel != 0 || !strings.EqualFold(strings.TrimSpace(text), s.selected.Name+", пати")) {
		return
	}
	id := int32(le.Uint32(msg[1:]))
	g := s.game
	g.mu.Lock()
	defer g.mu.Unlock()
	r := s.actor.roster()
	if r != nil && (len(r.members) == 0 || r.members[0] != s.actor) {
		return
	}
	if status {
		now := time.Now()
		if r == nil || now.Before(s.trioReplyAfter) {
			return
		}
		for _, a := range r.members {
			if a.id == id && a.name == name && a != s.actor {
				reply := "Ищем цель."
				if s.auto != nil || s.closingOn != nil || len(s.pending) > 0 {
					reply = "В бою."
				} else if s.health < .4*s.base().hp {
					reply = "Восстанавливаю здоровье."
				} else if plan := s.olympiadPlan(s.base()); plan != "" {
					reply = plan
					if s.arenaStatus != "" {
						reply += " " + s.arenaStatus
					}
				}
				if g.partySend(a, packet{0x4a}.ints(s.actor.id, 3).text(s.selected.Name).text(reply)) {
					s.trioReplyAfter = now.Add(3 * time.Second)
				}
				return
			}
		}
		return
	}
	if r != nil && len(r.members) >= 4 {
		return
	}
	for a := range g.chat {
		if a.id != id || a.name != name || a.roster() != nil || a.match.Load() != nil {
			continue
		}
		v := a.view.Load()
		if v != nil && !v.dead && distance3(v.point, position(s.selected)) <= 1250 {
			g.partyRequestLocked(s.actor, packet{0x29}.text(name).ints(3), time.Now())
		}
		return
	}
}
