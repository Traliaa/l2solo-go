package interlude

import "os"

// Bartz-1000 BotParty.java checks the team before opening a fight.
// FieldRally.local uses a 480-unit radius around the party's front.
// Leave movement and the timeout to the existing Interlude regroup logic.
func (p *huntingParty) bartzLeadCheck() (gather, rest bool) {
	if len(p.members) < 2 || os.Getenv("L2SOLO_BARTZ_LEAD") != "1" {
		return false, false
	}
	lead := p.members[0]
	// Do not make followers reverse course towards a moving leader.
	stationary := len(lead.move.path) == 0 && len(lead.move.remaining) == 0
	for _, s := range p.members {
		if !s.worldBot {
			continue
		}
		if stationary && s != lead && distance3(position(lead.selected), position(s.selected)) >= 480 {
			gather = true
		}
		base := s.base()
		if s.health < .66*base.hp || fieldRole(s) == 2 && float64(s.mp) < .15*base.mp {
			rest = true
		}
	}
	return gather, rest
}
