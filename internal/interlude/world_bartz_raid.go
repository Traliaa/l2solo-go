package interlude

import (
	"os"
	"time"
)

type bartzRaid struct {
	model                      *raidModel
	assigned                   bool
	routeBoss                  *npc
	regroup                    *raidCoalition
	coalition                  *raidCoalition
	plan                       *raidWatch
	planCheck, buyCheck        time.Time
	loot                       *bartzRaidLoot
	kitCheck                   time.Time
	travel                     *bartzTransit
	travelCheck                time.Time
	mass                       *bartzMass
	boss, target               *npc
	tank, medic, damage        *play
	roster                     *partyRoster
	retry, deadline, pullUntil time.Time
	followTo                   point
}

func (t *huntingParty) bartzRaidReady(now time.Time) (bartzRaid, bool) {
	r, ok := t.raidRosterReady(now)
	if ok && os.Getenv("L2SOLO_BARTZ_RAID_KIT") == "1" {
		for _, s := range t.members {
			if !s.raidEquipped() {
				return bartzRaid{}, false
			}
		}
	}
	return r, ok
}

func (t *huntingParty) raidRosterReady(now time.Time) (bartzRaid, bool) {
	var r bartzRaid
	if len(t.members) != 3 || t.trip != nil || t.coverTank != nil || now.Before(t.raid.retry) ||
		t.focus != nil && t.allowed(t.focus, now) {
		return r, false
	}
	r.roster = t.members[0].actor.roster()
	if r.roster == nil || len(r.roster.members) != 3 || r.roster.channelPool {
		return r, false
	}
	for _, s := range t.members {
		if !r.member(s) || s.game != t.members[0].game || !s.partyReady(now) || s.auto != nil || s.closingOn != nil || len(s.move.path) != 0 ||
			len(s.move.remaining) != 0 || s.controlled(now, true) || s.botQuarry != nil {
			return r, false
		}
		b := s.base()
		if b.level < 20 || b.hp <= 0 || b.mp <= 0 || s.health < .9*b.hp || float64(s.mp) < .50*b.mp {
			return r, false
		}
		switch classFamily(s.selected.ClassID) {
		case 4, 5, 6, 19, 20, 32, 33:
			r.tank = s
		case 15, 16, 17, 29, 30, 42, 43:
			for _, w := range s.aidSpells(now, b) {
				if w.id == 1011 || w.id == 1015 || w.id == 1217 || w.id == 1218 {
					r.medic = s
					break
				}
			}
		case 0, 10, 18, 25, 31, 38, 44, 49, 53:
			return r, false // first transfer not completed
		default:
			r.damage = s
		}
	}
	if r.tank == nil || r.medic == nil || r.damage == nil {
		return r, false
	}
	for _, s := range t.members {
		from, to := position(s.selected), position(r.tank.selected)
		if distance3(from, to) > 450 || !s.game.geo.huntSight(from, to) || !s.game.geo.canMoveToTarget(from, to, geoPolicy{}) {
			return r, false
		}
	}
	return r, true
}

func (r *bartzRaid) member(s *play) bool {
	return s.worldBot && !s.qaPilot && s.game.server.ID == 1 && s.ownsCharacter() && s.actor.mapBot &&
		s.actor.roster() == r.roster && r.roster.contains(s.actor.id) && s.actor.match.Load() == nil && r.channelMember(s.actor) &&
		s.game.geo != nil && s.raidPenalty == 0 && s.errand == nil && s.stall == nil && s.store == nil &&
		s.bazaar.visit == nil && s.arrival == nil && s.mount == 0 && s.seat == nil
}

func (r *bartzRaid) channelMember(a *participant) bool {
	v := a.looters.Load()
	if r.mass == nil {
		return v == nil
	}
	return v == r.mass.view && v.ids[a.id]
}

func (r *bartzRaid) ally(a *participant) bool {
	if r.mass != nil {
		return a != nil && a.mapBot && r.channelMember(a)
	}
	return a.roster() == r.roster
}

func (r *bartzRaid) mainTank() *play {
	if r.mass != nil {
		return r.mass.tank
	}
	return r.tank
}

func (t *huntingParty) bartzRaidEnabled() bool {
	if t.raid.mass != nil {
		return len(t.members) == 3 && t.members[0].game.server.ID == 1 && os.Getenv("L2SOLO_BARTZ_MASS") == "1"
	}
	return len(t.members) == 3 && t.members[0].game.server.ID == 1 && os.Getenv("L2SOLO_BARTZ_RAID") == "1"
}

// Neither a bot's target selection nor the current highest hate alone
// establishes ownership. Check even the lower entries and earlier damage.
func (r *bartzRaid) status(n *npc) (alive, free, tanked bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.hp <= 0 {
		return false, true, false
	}
	if n.resolving || n.rights.channel != nil && (r.mass == nil || r.mass.view.channel != n.rights.channel) || n.homePath != nil || n.victim != nil && !r.ally(n.victim) {
		return true, false, false
	}
	for a, v := range n.hate {
		if v > 0 && !r.ally(a) {
			return true, false, false
		}
	}
	for a, v := range n.damage {
		if v > 0 && !r.ally(a) {
			return true, false, false
		}
	}
	if r.mass != nil {
		return true, true, n.damage[r.mass.tank.actor] > 0
	}
	return true, true, n.hate[r.tank.actor] > 0
}

func (r *bartzRaid) reachable(n *npc) bool {
	to := n.location()
	if distance3(to, r.boss.point) > 900 || absDelta(to.z, r.boss.z) > 150 {
		return false
	}
	for _, s := range []*play{r.tank, r.damage, r.medic} {
		from := position(s.selected)
		level, _ := s.qaLevelXP()
		if s.visible[n.id] != n || level > n.data.Level+8 || n == r.boss && level+1 < n.data.Level ||
			absDelta(from.z, to.z) > 150 || distance3(from, to) > 1200 || !s.game.geo.huntSight(from, to) ||
			!s.game.geo.canMoveToTarget(from, to, geoPolicy{}) {
			return false
		}
	}
	return true
}

// Keep the boss as the party's world claim, even when attacking a guard.
// No spawn creation, scripted bosses, private instance or channel admission.
func (r *bartzRaid) pick(claims huntClaims, owner *huntingParty) *npc {
	b := r.boss
	if b.raid.down.Load() || claims[b] != nil && claims[b] != owner && (r.mass == nil || claims[b].raid.mass != r.mass) || !r.reachable(b) {
		return nil
	}
	if alive, free, _ := r.status(b); !alive || !free {
		return nil
	}
	for _, peer := range r.tank.peers {
		if v := peer.view; v != nil && !v.dead && v.assistTarget != nil && v.assistTarget.raid == b.raid {
			return nil
		}
	}
	var guard *npc
	from := position(r.mainTank().selected)
	current := r.target
	if r.mass != nil {
		current = r.mass.target
	}
	best := 900.
	coach, protecting := r.coachEnabled(), false
	for _, g := range b.raid.guards {
		alive, free, _ := r.status(g)
		if !alive {
			continue
		}
		if !free || g.raid != b.raid || claims[g] != nil && claims[g] != owner || !r.reachable(g) {
			return nil
		}
		d := distance3(from, g.location())
		if d > 900 {
			return nil
		}
		if g == current {
			d = -1
		}
		danger := coach && r.healerThreat(g)
		if guard == nil || danger && !protecting || danger == protecting && (d < best || d == best && g.id < guard.id) {
			guard, best, protecting = g, d, danger
		}
	}
	if guard != nil {
		return guard
	}
	return b
}

func (t *huntingParty) startBartzRaid(now time.Time) bool {
	r, ready := t.bartzRaidReady(now)
	if !ready || t.underAttack() {
		return false
	}
	from := position(r.tank.selected)
	learn := !t.raid.assigned && t.raid.routeBoss == nil && t.allowRaidModel()
	model := t.raid.model
	if model != nil && !model.matches(&r) {
		t.raid.model, model = nil, nil
	}
	level, action := int32(0), 0
	if learn {
		level, _ = r.tank.qaLevelXP()
	}
	best := 0.
	var boss, target *npc
	for _, n := range r.tank.visible {
		if n == nil || n.raid == nil || n.raid.boss != n || n.data.Type != "RaidBoss" || n.raid.down.Load() {
			continue
		}
		d := distance3(from, n.location())
		if d > 700 {
			continue
		}
		cost, key := d, 0
		if learn {
			key = raidAction(n.data.Level-level, d)
			if model != nil {
				cost = model.rows[key].cost(d)
			}
		}
		if boss != nil && (cost > best || cost == best && n.id >= boss.id) {
			continue
		}
		r.boss = n
		if first := r.pick(t.claims, t); first != nil {
			boss, target, best, action = n, first, cost, key
		}
	}
	if boss == nil {
		return false
	}
	r.boss, r.target = boss, target
	if learn {
		if model == nil {
			model = &raidModel{roster: r.roster, roles: r.modelRoles()}
		}
		r.model = model
		model.start(now, action, &r)
	}
	r.deadline, r.pullUntil = now.Add(5*time.Minute), now.Add(20*time.Second)
	t.raid, t.focus = r, boss
	openRaidLoot(boss, []*huntingParty{t})
	return true
}

func (t *huntingParty) raidIntact(now time.Time) bool {
	r := &t.raid
	if !t.bartzRaidEnabled() || t.trip != nil || t.focus != r.boss || !now.Before(r.deadline) {
		return false
	}
	for _, s := range t.members {
		if s != r.tank && s != r.medic && s != r.damage || !r.member(s) || distance3(position(s.selected), r.boss.point) > 1200 {
			return false
		}
	}
	if _, free, _ := r.status(r.boss); !free {
		return false
	}
	if _, free, _ := r.status(r.target); !free {
		return false
	}
	return true
}

func (t *huntingParty) leaveBartzRaid(now time.Time) error {
	if t.raid.mass != nil {
		return t.raid.mass.close(now)
	}
	b := t.raid.boss
	if b == nil {
		return nil
	}
	if t.raid.loot != nil {
		b.raid.loot.CompareAndSwap(t.raid.loot, nil)
	}
	owned := func(n *npc) bool { return n != nil && n.raid == b.raid }
	for _, s := range t.members {
		if !s.worldBot || !s.ownsCharacter() {
			continue
		}
		if owned(s.auto) || owned(s.closingOn) || len(s.pending) > 0 && owned(s.pending[0].target) {
			if err := s.action(packet{0x37}.short(0), now); err != nil {
				return err
			}
		}
		if path := s.move.path; s == t.raid.medic && len(path) > 0 && path[len(path)-1] == t.raid.followTo && s.shieldWalk == nil {
			if err := s.send(s.stopMoving()); err != nil {
				return err
			}
		}
	}
	model := t.finishRaidModel(now)
	if t.focus == b {
		t.focus = nil
	}
	t.raid = bartzRaid{retry: now.Add(time.Minute), model: model}
	return nil
}

// RaidCare is served by aid before this step. Keep the healer in reach
// without using its MP for damage or cancelling a live healing cast.
func (r *bartzRaid) follow(now time.Time) error {
	s := r.medic
	from, to := position(s.selected), position(r.tank.selected)
	if distance3(from, to) <= 450 || !s.partyReady(now) || len(s.move.path) != 0 || len(s.move.remaining) != 0 ||
		s.controlled(now, true) || !s.game.geo.huntSight(from, to) || !s.game.geo.canMoveToTarget(from, to, geoPolicy{}) {
		return nil
	}
	r.followTo = to
	return s.processAt(s.ctx, packet{1}.ints(to.x, to.y, to.z, from.x, from.y, from.z, 1), now)
}

func (t *huntingParty) bartzRaidPulse(now time.Time) (bool, error) {
	r := &t.raid
	if r.plan != nil {
		if t.underAttack() || !now.Before(r.plan.until) {
			if r.regroup != nil {
				r.regroup.endRegroup(now, false)
				return false, nil
			}
			if r.coalition != nil {
				r.coalition.cancel(now)
				return false, nil
			}
			r.plan, r.planCheck = nil, now.Add(time.Minute)
			return false, nil
		}
		t.waitingParty = true
		return true, nil
	}
	if trip := r.travel; trip != nil {
		if t.underAttack() || trip.boss.raid.down.Load() {
			return false, trip.release(now, false)
		}
		return true, nil
	}
	if r.boss == nil && (!t.bartzRaidEnabled() || !t.startBartzRaid(now)) {
		return false, nil
	}
	if !t.raidIntact(now) {
		return false, t.leaveBartzRaid(now)
	}
	target := r.pick(t.claims, t)
	if target == nil {
		return false, t.leaveBartzRaid(now)
	}
	if target != r.target {
		for _, s := range []*play{r.tank, r.damage} {
			if s.auto == r.target || s.closingOn == r.target || len(s.pending) > 0 && s.pending[0].target == r.target {
				if err := r.releaseTarget(s, now); err != nil {
					return true, err
				}
			}
		}
		r.target, r.pullUntil = target, now.Add(20*time.Second)
		if target == r.boss && r.model != nil {
			// Guard rewards alone cannot confirm a boss kill.
			r.model.xp = r.modelXP()
		}
		if r.mass != nil {
			r.mass.target = target
		}
	}
	alive, free, tanked := r.status(target)
	if !alive || !free || !tanked && !now.Before(r.pullUntil) {
		return false, t.leaveBartzRaid(now)
	}
	if r.mass != nil {
		if wait, err := r.mass.gather(t, now); wait || err != nil {
			return wait, err
		}
	}
	if err := r.follow(now); err != nil {
		return true, err
	}
	if r.mainTank() != r.tank && !tanked {
		return true, nil
	}
	if r.coachEnabled() && r.mainTank() == r.tank && r.healerThreat(target) {
		if cast, err := r.coverHealer(target, now); cast || err != nil {
			return true, err
		}
	}
	if err := r.tank.engageMob(target, now); err != nil {
		return true, err
	}
	if tanked {
		return true, r.damage.engageMob(target, now)
	}
	return true, nil
}
