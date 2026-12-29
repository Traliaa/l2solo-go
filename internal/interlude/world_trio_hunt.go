package interlude

import (
	"strings"
	"time"
)

// Run the ordinary session tick, including visibility, signed-off rewards,
// party distribution and persisted drops. No synthetic combat or inventory.
func (t *huntingParty) pulse(now time.Time) error {
	for _, s := range t.members {
		s.advance(now)
		if len(s.move.path) == 0 && len(s.move.remaining) > 0 {
			s.nextSegment(now)
		}
		if err := s.syncNPCs(); err != nil {
			return err
		}
		if err := s.tick(now); err != nil {
			return err
		}
		if err := s.syncPeers(); err != nil {
			return err
		}
		if s.health <= 0 {
			return s.process(s.ctx, packet{0x6d}.ints(0))
		}
	}
	lead := t.members[0]
	if !t.assemble(now) {
		return nil
	}
	for _, s := range t.members {
		if s.actor.match.Load() != nil {
			return nil
		}
	}
	if !t.allowed(t.focus, now) {
		t.focus = nil
		for _, s := range t.members {
			if s.auto != nil || s.closingOn != nil {
				if err := s.process(s.ctx, packet{0x37}.short(0)); err != nil {
					return err
				}
			}
			if s.picking != 0 {
				return nil
			}
			if len(s.pending) > 0 || s.health < .4*s.base().hp {
				return nil
			}
		}
		for _, s := range t.members {
			for id, d := range s.seen {
				if d.owner == s.actor.id && distance3(position(s.selected), d.point) <= 800 && now.Sub(d.at) >= 500*time.Millisecond {
					return s.process(s.ctx, packet{4}.ints(id, 0, 0, 0).bytes(0))
				}
			}
		}
		best := 901.
		for _, n := range lead.visible {
			if !t.allowed(n, now) {
				continue
			}
			d := distance3(position(lead.selected), n.location())
			if d < best {
				best, t.focus = d, n
			}
		}
	}
	home := t.home
	for i, s := range t.members {
		if s.auto != nil || s.closingOn != nil || len(s.pending) > 0 || len(s.move.path) > 0 || now.Before(s.ready) {
			continue
		}
		if n := t.focus; n != nil && s.visible[n.id] == n {
			if err := s.process(s.ctx, packet{4}.ints(n.id, 0, 0, 0).bytes(0)); err != nil {
				return err
			}
			continue
		}
		from := position(s.selected)
		dest := home
		dest.x += int32(i-1) * 32
		if distance2(from, dest) < 90 {
			continue
		}
		if err := s.process(s.ctx, packet{1}.ints(dest.x, dest.y, dest.z, from.x, from.y, from.z, 1)); err != nil {
			return err
		}
	}
	return nil
}

func (t *huntingParty) allowed(n *npc, now time.Time) bool {
	if n == nil || n.data == nil || n.data.Type != "Monster" || n.raid != nil || n.castleGuard || n.castleTower || n.dwarfOwner != 0 {
		return false
	}
	lead := t.members[0]
	if lead.visible[n.id] != n || n.data.Level > lead.base().level+2 || distance2(n.location(), t.home) > 900 || n.health(now, 0) <= 0 {
		return false
	}
	n.mu.Lock()
	enemy := n.enemy()
	n.mu.Unlock()
	group := lead.actor.roster()
	return enemy == nil || enemy == lead.actor || group != nil && enemy.roster() == group
}

// A player asks in normal chat and still has to accept the server invitation.
func (s *play) trioInvite(msg packet) {
	if !s.worldBot || len(msg) < 9 || msg[0] != 0x4a || le.Uint32(msg[5:]) != 0 || s.health <= 0 {
		return
	}
	name, rest := readText(msg[9:], 32)
	text, tail := readText(rest, 105)
	if tail == nil || len(tail) != 0 || !strings.EqualFold(strings.TrimSpace(text), s.selected.Name+", пати") {
		return
	}
	id := int32(le.Uint32(msg[1:]))
	g := s.game
	g.mu.Lock()
	defer g.mu.Unlock()
	r := s.actor.roster()
	if r != nil && (len(r.members) >= 4 || r.members[0] != s.actor) {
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
