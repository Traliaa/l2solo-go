package interlude

import (
	"os"
	"time"
)

// BotParty.adapt counts damage dealers only. Use Population.roleFor
// after resolving the Interlude third profession to its base class.
func bartzChantVoice(class int32) int {
	class = classFamily(class)
	switch class {
	case 5, 6, 20, 33, 16, 51, 52, 17, 43, 30, 34, 21:
		return 0
	}
	if bartzMage(class) {
		return 1
	}
	return -1
}

// Only entries shared by BotParty.support's lists and the CT0 loaders.
// The physical song/dance lists have no matching CT0 implementation.
func bartzChantList(class int32) []int32 {
	switch classFamily(class) {
	case 21:
		return []int32{363, 349}
	case 34:
		return []int32{365}
	case 52:
		return []int32{1363}
	}
	return nil
}

// BotParty.maintain checks the performer's own effects. Include a delivery
// waiting in the inbox and avoid replacing an equivalent abnormal group.
func (s *play) bartzChantActive(group string, now time.Time) bool {
	for _, b := range s.boosts {
		if b.group == group && now.Before(b.until) {
			return true
		}
	}
	q := &s.actor.shields
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, b := range q.pending {
		if b.group == group && now.Before(b.until) {
			return true
		}
	}
	return false
}

func (s *play) bartzChantAudience(r *partyRoster, w *attackSkill) bool {
	near, magic := false, 0
	for _, a := range r.members {
		if a == s.actor || a.roster() != r {
			continue
		}
		peer := s.peers[a.id]
		if peer.actor != a {
			continue
		}
		if v := s.chantPeer(peer, w); v != nil {
			near = true
			magic += bartzChantVoice(v.class)
		}
	}
	return near && (w.id == 1363 || magic > 0)
}

func (s *play) bartzChantReady(d skillDefinition, stats template, now time.Time) bool {
	// Use the very same increasing song costs and passives as skillAction.
	w := stats.castDefinition(d).Attack
	if d.disabled || w == nil || w.id != d.ID || w.rank != 1 || d.DisplayLevel != w.rank ||
		!w.aura || w.area != 1000 || w.modifier == nil || w.modifier.duration <= 0 || w.modifier.group == "" ||
		w.cost <= 0 || w.initial < 0 || w.hit <= 0 || w.reuse <= 0 || !s.canCastModifier(now, stats, w) ||
		s.bartzChantActive(w.modifier.group, now) {
		return false
	}
	if w.id == 1363 {
		return w.consumeID == 3031 && w.consumeCount == 40 && s.count(3031) >= 40 && s.ownsCharacter()
	}
	return song(w.id) && w.consumeID == 0 && stats.pSpeed > 0 && (w.id != 365 || stats.pass.weapon == "DUAL")
}

func (t *huntingParty) bartzChant(now time.Time) (bool, error) {
	if os.Getenv("L2SOLO_BARTZ_CHANTS") != "1" || t.focus != nil || t.trip != nil {
		return false, nil
	}
	for _, s := range t.members {
		order := bartzChantList(s.selected.ClassID)
		if len(order) == 0 || !s.partyReady(now) || s.actor == nil || s.actor.match.Load() != nil || s.mount != 0 ||
			s.controlled(now, false) || s.auto != nil || s.closingOn != nil || len(s.move.path) > 0 || len(s.move.remaining) > 0 {
			continue
		}
		r := s.actor.roster()
		if r == nil || len(r.members) < 2 {
			continue
		}
		stats, _, _ := s.attributes()
		if !finitePositive(stats.mp) || float64(s.mp) < .20*stats.mp {
			continue
		}
		for _, id := range order {
			for _, d := range s.learned {
				if d.ID != id || !s.bartzChantReady(d, stats, now) || !s.bartzChantAudience(r, d.Attack) {
					continue
				}
				if bartzBuffEmergency(r) || t.underAttack() {
					return false, nil
				}
				err := s.action(packet{0x2f}.ints(id, 0).bytes(0), now)
				return len(s.pending) > 0, err
			}
		}
	}
	return false, nil
}
