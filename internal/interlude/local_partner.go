//go:build localdev && botworldtest

package interlude

import "time"

// Read immutable party and presence snapshots. Only the local world loop
// may issue commands to its fighter; it never drives the leader's session.
type localPartner struct {
	duel     managedDuel
	behavior *managedBehavior
	localMemory
	team   *botParty
	leader *participant
	target *npc
}

func (p *localPartner) answer(s *play, now time.Time) {
	a, g := s.actor, s.game
	if !a.pendingInvite.Load() {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.expireInvite(a, now)
	i := a.invite
	if i == nil || i.kind != 0 || i.guest != a {
		return
	}
	lead := i.leader
	v := lead.view.Load()
	rel := p.memory.Snapshot(int64(a.id), int64(lead.id), now, nil)
	accept := int32(0)
	if s.health > 0 && v != nil && !v.dead && distance3(position(s.selected), v.point) <= 1250 && rel.PartyRefusal(a.match.Load() != nil || lead.match.Load() != nil, false) == "" {
		accept = 1
	}
	g.partyRequestLocked(a, packet{0x2a}.ints(accept), now)
}

func (p *localPartner) prepare(s *play, now time.Time) error {
	p.drain(now)
	p.answer(s, now)
	p.drain(now)
	p.recruit(s, now, nil)
	var leader *participant
	var target *npc
	if r := s.actor.roster(); r != nil && r.members[0] != s.actor {
		leader = r.members[0]
		if v := leader.view.Load(); v != nil && !v.dead && leader.roster() == r && distance3(position(s.selected), v.point) <= 1500 {
			n := v.leaderTarget
			if ordinaryHuntMob(n) && s.visible[n.id] == n {
				at := n.location()
				if absDelta(v.z, at.z) <= 1200 && distance3(v.point, at) <= 1500 && n.health(now, 0) > 0 {
					target = n
				}
			}
		}
	}
	if leader == p.leader && target == p.target {
		return nil
	}
	p.leader, p.target = leader, target
	// Stop a previous pull before the next automatic swing or pursuit tick.
	if s.health <= 0 {
		return nil
	}
	if err := s.action(packet{0x37}.short(0), now); err != nil {
		return err
	}
	s.stopMoving()
	return nil
}

func (w *localWorld) assistLeader(p *botParty, s *play, r *partyRoster, now time.Time) error {
	p.focus = nil
	leader := r.members[0]
	v := leader.view.Load()
	if leader != w.partner.leader || v == nil || v.dead || leader.roster() != r || s.actor.roster() != r {
		return nil
	}
	if s.picking != 0 || len(s.pending) > 0 || s.auto != nil || s.closingOn != nil {
		return nil
	}
	at := position(s.selected)
	if n := w.partner.target; n != nil && n == v.leaderTarget {
		if st, ok := w.sight.states[n]; ok && s.soloCandidate(st, at) {
			p.focus = n
			return s.engage(now, n, true)
		}
	}
	if busy, err := p.collect(now); busy || err != nil {
		return err
	}
	if distance3(at, v.point) > 120 && (len(s.move.path) == 0 || distance3(s.move.path[len(s.move.path)-1], v.point) > 120) {
		return s.partyMove(now, v.point)
	}
	return nil
}
