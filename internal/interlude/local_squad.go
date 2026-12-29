//go:build localdev && botworldtest

package interlude

import (
	"errors"
	"time"

	pop "l2solo/internal/bots/population"
)

// The fixture supplies role preferences, not a CT0 party. Use the C4
// composition and leader rules before sending any invitations.
func (w *localWorld) formSquad(p *botParty, now time.Time) error {
	for i, b := range p.roster {
		s := p.members[b.ID]
		if b.Role == "healer" && squadHeal(s) == nil {
			return errors.New("local squad healer needs a resolved Heal rank")
		}
		memory := w.squad[s].memory
		p.roster[i].Memory = map[int64]pop.Feelings{}
		for _, other := range p.roster {
			if other.ID == b.ID {
				continue
			}
			rel := memory.Snapshot(b.ID, other.ID, now, nil)
			if rel.PartyRefusal(false, false) != "" {
				return errors.New("local squad relationship veto")
			}
			p.roster[i].Memory[other.ID] = rel.Feelings
		}
	}
	group := (pop.PartyLimits{Minimum: 3, Maximum: 3}).FormParty(p.roster)
	if len(group) != 3 {
		return errors.New("no compatible local hunting group")
	}
	lead := group.Leader()
	for i, b := range group {
		if b.ID == lead.ID {
			group[0], group[i] = group[i], group[0]
			break
		}
	}
	p.roster, p.live = group, true
	for _, s := range p.members {
		w.squad[s].team = p
	}
	return w.assemble(p, now)
}

func (w *localWorld) assemble(p *botParty, now time.Time) error {
	g := w.game
	leader := p.members[p.roster[0].ID].actor
	g.mu.Lock()
	defer g.mu.Unlock()
	inviter := leader
	for _, s := range p.members {
		if r := s.actor.roster(); r != nil {
			inviter = r.members[0]
			break
		}
	}
	if p.members[int64(inviter.id)] == nil {
		return nil // Wait for the player to transfer leadership.
	}
	for _, b := range p.roster {
		a := p.members[b.ID].actor
		if a == inviter || a.roster() != nil && a.roster() == inviter.roster() {
			continue
		}
		if a.roster() != nil || a.here.Load() == nil || inviter.here.Load() == nil || distance3(inviter.here.Load().point, a.here.Load().point) > 1250 {
			return errors.New("local squad member unavailable")
		}
		if !g.partyRequestLocked(inviter, packet{0x29}.text(a.name).ints(3), now) || a.invite == nil || a.invite.leader != inviter {
			return errors.New("local squad offer failed")
		}
		if !g.partyRequestLocked(a, packet{0x2a}.ints(1), now) || a.roster() == nil || a.roster() != inviter.roster() {
			return errors.New("local squad invitation failed")
		}
	}
	if inviter != leader && !g.partyRequestLocked(inviter, packet{0xd0}.short(4).text(leader.name), now) {
		return errors.New("cannot transfer squad leadership")
	}
	return nil
}

func (w *localWorld) maintainSquad(now time.Time) error {
	for _, s := range w.owned {
		partner := w.squad[s]
		if s.actor.events.Load() == nil {
			s.actor.events.Store(partner.box)
			s.publishPeer()
		}
		partner.drain(now)
	}
	for i := range w.parties {
		p := &w.parties[i]
		if len(p.roster) != 3 {
			continue
		}
		leader := p.members[p.roster[0].ID]
		if err := w.assemble(p, now); err != nil {
			return err
		}
		w.squad[leader].recruit(leader, now, nil)
	}
	return nil
}

// Use the learned Interlude spell when present. The isolated combat
// fixtures also supply resolved ranks in the older support format.
func squadHeal(s *play) *attackSkill {
	t, _, _ := s.attributes()
	return resolvedHeal(t)
}
func resolvedHeal(t template) *attackSkill {
	for _, d := range t.skills {
		if d.ID != 1011 || d.disabled {
			continue
		}
		if w := d.Attack; w != nil {
			if w.id == 1011 && w.rank > 0 && finitePositive(w.heal) && w.cost > 0 && w.initial >= 0 && w.reach > 0 && w.escape > 0 && w.hit > 0 && w.reuse > 0 {
				return w
			}
			continue
		}
		if reach, ok := supportRank(d); ok {
			return &attackSkill{id: d.ID, rank: d.DisplayLevel, cost: d.Cost, heal: d.Bonus, hit: d.Hit, reuse: d.Delay, reach: int32(reach), escape: int32(reach)}
		}
	}
	return nil
}

// Add the human's published vitals to the C4 decision only. All heals,
// including those between bots, use the normal Interlude caster and inbox.
func (p *botParty) healSquad(now time.Time) error {
	var h *play
	for _, b := range p.roster {
		if b.Role == "healer" {
			h = p.members[b.ID]
		}
	}
	if h == nil || h.health <= 0 || len(h.pending) > 0 || now.Before(h.ready) || len(h.move.path) > 0 {
		return nil
	}
	r := h.actor.roster()
	if r == nil {
		return nil
	}
	skill := squadHeal(h)
	t, _, _ := h.attributes()
	if skill == nil || !h.canCastModifier(now, t, skill) || supportDanger(h, t.hp) {
		return nil
	}
	view := p.view(now)
	if view == nil {
		return nil
	}
	id := int64(h.actor.id)
	caster := view[id]
	cost := float64(skill.cost) + float64(skill.initial)
	caster.Skills = []pop.PartySkill{{ID: 1011, Level: int(skill.rank), Kind: "heal", Target: "friendly", Power: skill.heal, MP: cost, Range: float64(skill.reach)}}
	view[id] = caster
	// A critical but unreachable ally must not starve a reachable one.
	members := make(pop.Party, 0, len(r.members))
	from := position(h.selected)
	for _, a := range r.members {
		key := int64(a.id)
		if a != h.actor {
			peer := h.peers[a.id]
			v := a.view.Load()
			if peer.actor != a || !v.selectable(from) || peer.view.generation != v.generation || a.roster() != r || distance3(from, v.point) > float64(skill.reach) || !h.game.geo.canSeeTarget(from, v.point) {
				continue
			}
			if p.members[key] == nil {
				view[key] = pop.PartyFighter{HP: float64(v.hp), MaxHP: float64(v.maxHP)}
				defer delete(view, key)
			}
		}
		members = append(members, pop.PartyCandidate{Hunter: pop.Hunter{ID: key}})
	}
	// Ordinary hunts use the 70% threshold, not the raid tank override.
	cast := members.Heal(view, id, 0, now.UnixMilli())
	target := view[cast.Target]
	if cast.Skill != 1011 || (float64(h.mp)-cost < .18*t.mp && target.HP > .30*target.MaxHP) {
		return nil
	}
	if cast.Target == id {
		return h.castAt(now, nil, t, skill, knownPeer{})
	}
	peer := h.peers[int32(cast.Target)]
	if peer.actor == nil || peer.actor.roster() != r {
		return nil
	}
	h.target = peer.actor.id
	return h.startPeerShield(now, t, skill, peer)
}
