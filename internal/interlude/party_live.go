package interlude

import (
	"time"
)

// Membership and invitations are owned by Game.mu. Delivery always goes
// through the recipient's connection, including after a party leader leaves.
type clanInvitation struct {
	academy bool
	from    *participant
	until   time.Time
	clan    bool
}

func (g *Game) notifyLocked(a *participant, p packet) bool {
	select {
	case g.chat[a] <- p:
		return true
	default:
		return false
	}
}
func (s *play) socialRequest(b []byte) error {
	g, a := s.game, s.actor
	if !s.ownsCharacter() || (b[0] == 0x24 || b[0] == 0x29) && (s.flood == nil || !s.flood.Allow()) {
		return s.send(packet{37})
	}
	if len(b) == 9 && b[0] == 0x24 && int32(le.Uint32(b[5:])) == -1 {
		found, err := s.academyExists()
		if err != nil {
			return err
		}
		if !found {
			return s.send(packet{37})
		}
	}
	g.mu.Lock()
	ok := g.socialLocked(a, b, s.commandTime())
	g.mu.Unlock()
	if !ok {
		return s.send(packet{37})
	}
	return nil
}
func (g *Game) socialLocked(a *participant, b []byte, now time.Time) bool {
	if len(b) != 9 || b[0] != 0x24 || !a.clan.leader {
		return false
	}
	unit := int32(le.Uint32(b[5:]))
	if unit != 0 && (unit != -1 || a.clan.rank < 5 || g.dwarves == nil || g.dwarves.pages[118] == nil) {
		return false
	}
	for v := range g.chat {
		if v.id != int32(le.Uint32(b[1:])) {
			continue
		}
		// A volunteer can reply while the bot founder reads the clan roster.
		// Serialize this last check with delivery of both chat and invitation.
		if a.worldHunter && a.mapBot && g.guildPromisedLocked(v, now) {
			return false
		}
		invite := packet{0x32}.ints(a.id).text(a.clan.name)
		if unit == -1 {
			view := v.view.Load()
			if view == nil || !academyEligible(view.class, view.level) {
				return false
			}
			invite = invite.ints(-1).text(a.clan.name)
		}
		if v == a || now.Before(v.clanInvite.until) || v.clan.id != 0 || !g.notifyLocked(v, invite) {
			return false
		}
		v.clanInvite = clanInvitation{academy: unit == -1, from: a, until: now.Add(15 * time.Second), clan: true}
		return true
	}
	return false
}
func (s *play) shareFortune(now time.Time, b herbEffect) {
	g := s.game
	g.mu.Lock()
	defer g.mu.Unlock()
	if p := s.actor.roster(); p != nil {
		for _, other := range p.members {
			if other != s.actor {
				s.sendFortune(other, now, b)
			}
		}
	}
}
func (s *play) sendFortune(other *participant, now time.Time, b herbEffect) {
	q := &other.shields
	q.mu.Lock()
	defer q.mu.Unlock()
	if v := other.view.Load(); v != nil && !v.dead && distance3(position(s.selected), v.point) <= 1000 {
		q.enqueue(now, shieldDelivery{herbEffect: b, from: s.actor.id})
	}
}

func (s *play) clanMessage(text string) error {
	g, a := s.game, s.actor
	g.mu.Lock()
	ok := a.clan.id != 0
	if ok {
		msg := packet{0x4a}.ints(a.id, 4).text(a.name).text(text)
		for b := range g.chat {
			if a.clan.id == b.clan.id {
				g.notifyLocked(b, msg)
			}
		}
		if g.bartzClanEnabled() || g.bartzClanGrowthEnabled() {
			s.bartzClanChatLocked(text, s.commandTime())
		}
	}
	g.mu.Unlock()
	if !ok {
		return s.send(packet{37})
	}
	if g.bartzGuildRecruitEnabled() && guildRecruitQuestion(text) {
		s.bartzGuildRecruit(s.commandTime())
	}
	return nil
}
