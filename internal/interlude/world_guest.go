package interlude

import "time"

// Observe a committed attack, never a look at an NPC. Neutral pulls still
// pass through the normal range, claim, level and regroup checks.
func (t *huntingParty) playerPull() *npc {
	lead := t.members[0]
	if r := lead.actor.roster(); r != nil {
		for _, a := range r.members {
			if a.mapBot || a.roster() != r || lead.peers[a.id].actor != a || a.match.Load() != nil {
				continue
			}
			if v := a.view.Load(); v != nil && !v.dead && v.assistTarget != nil {
				if bartzAidEnabled() && !lead.bartzAssist(lead.peers[a.id], v) {
					continue
				}
				return v.assistTarget
			}
		}
	}
	return nil
}

// Actual threats outrank a committed attack on a neutral mob.
// Apply this only once all normal restrictions on neutral pulls have passed.
func assistRank(rank int, n, assist *npc) int {
	if rank > 1 || rank == 1 && n == assist {
		return rank + 1
	}
	return rank
}

// One immutable offer per death. Only the player's session can accept it.
type partyRaise struct {
	request    uint32
	caster     *participant
	group      *partyRoster
	generation uint64
	until      time.Time
}

func (o *partyRaise) valid(a *participant) bool {
	// PC_BODY has no party restriction. Only the bot's party offer is roster-bound.
	if o.request == 0 && (a.roster() != o.group || o.caster.roster() != o.group) {
		return false
	}
	if a.world == nil || a.world != o.caster.world || a.field.Load() != nil || o.caster.field.Load() != nil {
		return false
	}
	if a.match.Load() != nil || o.caster.match.Load() != nil {
		return false
	}
	v, h := a.view.Load(), o.caster.view.Load()
	return v != nil && v.dead && !v.blessing && !v.siegeBlocksRaise && v.generation == o.generation && h != nil && !h.dead
}

// Serialize delivery with publication of a new life or logout.
func (a *participant) deliverRaise(o *partyRaise) bool {
	a.shields.mu.Lock()
	defer a.shields.mu.Unlock()
	return o.valid(a) && a.raise.CompareAndSwap(nil, o)
}

func (s *play) raiseGuest(now time.Time) error {
	r := s.actor.roster()
	if r == nil || s.controlled(now, false) {
		return nil
	}
	for _, a := range r.members {
		if a.mapBot || a.raise.Load() != nil || s.peers[a.id].actor != a {
			continue
		}
		v := a.view.Load()
		if v == nil || !v.dead {
			continue
		}
		base := s.base()
		for _, d := range base.skills {
			if d.disabled || d.ID != 1016 || now.Before(s.skillReuse[d.ID]) {
				continue
			}
			reach, ok := supportRank(d)
			if !ok || s.mp < d.Initial || s.mp-d.Initial < d.Cost {
				continue
			}
			o := &partyRaise{caster: s.actor, group: r, generation: v.generation}
			valid := func() bool {
				if s.actor != o.caster || !s.inside || s.health <= 0 || s.mp < d.Cost || s.peers[a.id].actor != a || a.raise.Load() != nil || !o.valid(a) || supportDanger(s, base.hp) {
					return false
				}
				from := position(s.selected)
				dest := a.view.Load()
				return dest != nil && dest.point == v.point && distance3(from, v.point) <= float64(reach) && s.game.geo.canSeeTarget(from, v.point)
			}
			if valid() {
				return s.launchSupport(now, a, v.point, d, valid, func(at time.Time) (bool, error) {
					o.until = at.Add(time.Minute)
					if !a.deliverRaise(o) {
						return false, nil
					}
					s.mp -= d.Cost
					return true, nil
				})
			}
		}
	}
	return nil
}

// The target session may already have synchronized a new siege before
// publishing its next peer view. Recheck locally at display and consent.
func (s *play) siegeBlocksRaise() bool {
	f := s.battlefield
	if !s.inSiege(f) || f.retired.Load() {
		return false
	}
	clan := s.actor.clan.id
	return clan == 0 || !f.castle.Attackers[clan] && !f.castle.Defenders[clan]
}

func (s *play) receivePartyRaise(now time.Time) error {
	o := s.actor.raise.Load()
	if o == nil || o == s.partyOffer || !now.Before(o.until) || !o.valid(s.actor) || s.siegeBlocksRaise() {
		return nil
	}
	s.partyOffer = o
	return s.send(packet{0xed}.ints(revivePrompt, 1, 0).text(o.caster.name).ints(0, int32(o.request)))
}
func (s *play) answerPartyRaise(b []byte) error {
	if len(b) != 13 {
		return errPacket
	}
	if le.Uint32(b[1:]) != revivePrompt {
		return nil
	}
	o := s.partyOffer

	// Claim exactly the displayed offer. A disconnected caster can be
	// replaced between validation and the response. The expired marker
	// suppresses automatic retries until the next life.
	if o == nil || o.request != le.Uint32(b[9:]) || !s.commandTime().Before(o.until) || !o.valid(s.actor) || s.siegeBlocksRaise() || !s.actor.raise.CompareAndSwap(o, &partyRaise{}) {
		return nil
	}
	s.partyOffer = nil
	if le.Uint32(b[5:]) != 1 {
		return nil
	}
	t, _, _ := s.attributes()
	s.restoreLife(t.hp*.7, t.level)
	s.publishPeer()
	return s.send(packet{7}.ints(s.selected.ObjectID), s.info(), s.vitals(), s.effects(s.commandTime()))
}
