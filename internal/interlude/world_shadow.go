package interlude

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Preference for the ordinary population, not a CT0 restriction on players.
func (s *play) shadowChoice() int32 {
	return preferredShadowD(s.selected.ClassID, slices.ContainsFunc(s.bag(), func(v held) bool { return v.EquippedSlot == 8 && v.def.isShield() }))
}

func preferredShadowD(class int32, shield bool) int32 {
	switch class {
	case 4, 19, 32, 45:
		if shield {
			return 8822
		}
		return 8821
	case 11, 15:
		return 8824
	case 22, 35:
		return 8825
	case 56:
		return 8823
	}
	return 0
}

// Trade restrictions include pet transfers. They must not block a bot
// from equipping its own paid weapon after reconnecting mid-exchange.
func (s *play) recoverShadowWeapon(v *held) bool {
	return v.ShadowMinutes > 0 && v.ObjectID > 0 && v.def.grade == "D" && s.worldBot && !s.localMapBot && !s.qaPilot &&
		s.game.server.ID == 1 && s.activeSlot == 0 && strings.HasPrefix(s.user, "w1_starter_") && s.ownsCharacter() &&
		s.base().level < 40 && v.ItemID == s.shadowChoice()
}

// Do not start a fresh pull in the final scheduled minute. An already
// committed attack and defensive responses still run normally.
func (s *play) lastShadowMinute() bool {
	if len(s.shadowDue) == 0 || !s.worldBot || s.qaPilot || s.localMapBot || s.game.server.ID != 1 || !strings.HasPrefix(s.user, "w1_starter_") {
		return false
	}
	for _, v := range s.bag() {
		if v.EquippedSlot == 7 && v.ShadowMinutes == 1 && !s.shadowDue[v.ObjectID].IsZero() {
			return true
		}
	}
	return false
}

func (s *play) shadowTrip(m *courseMap, now time.Time) *courseTrip {
	if s.game.shadow == nil || !m.racial || s.qaPilot || s.localMapBot || !s.worldBot || s.activeSlot != 0 ||
		s.game.server.ID != 1 || !strings.HasPrefix(s.user, "w1_starter_") || !s.ownsCharacter() || now.Before(s.shadowRetry) ||
		s.count(8869) == 0 {
		return nil
	}
	level := s.base().level
	if level < 20 || level >= 40 {
		return nil
	}
	wanted := s.shadowChoice()
	if wanted == 0 {
		return nil
	}
	for _, v := range s.bag() {
		if v.def.slot == 7 && (v.ShadowMinutes > 0 || v.def.grade == "D" || v.ItemID >= 3026 && v.ItemID <= 3029) {
			return nil
		}
	}
	_, list := s.shadowMenu()
	f := s.game.shadow.lists[list]
	if f == nil || !s.canReceivePile(&pile{item: wanted, count: 1}) {
		return nil
	}
	var winner *npc
	best := float64(221)
	from := position(s.selected)
	for _, n := range s.visible {
		if n.data.ID == 30508 || !slices.Contains(f.NPCs, n.data.ID) || !hasBypass(n.data.pages[0], "Script ShadowWeapons") {
			continue
		}
		d := distance3(from, n.location())
		if d > 220 || d > best || d == best && winner != nil && n.id >= winner.id || s.game.geo == nil || !s.game.geo.canSeeTarget(from, n.location()) {
			continue
		}
		winner, best = n, d
	}
	// Beyond interaction range use only an indexed, directly walkable
	// vendor. Check both directions because CT0 edges may be one-way.
	var field *point
	deadline := 15 * time.Second
	if winner == nil && s.game.geo != nil && !s.controlled(now, true) {
		best = 4000
		for _, id := range f.NPCs {
			if id == 30508 {
				continue
			}
			for _, n := range m.byID[id] {
				at := n.location()
				d := distance3(from, at)
				if d <= 220 || d > best || d == best && winner != nil && n.id >= winner.id || !hasBypass(n.data.pages[0], "Script ShadowWeapons") {
					continue
				}
				if !s.game.geo.canMoveToTarget(from, at, geoPolicy{}) || !s.game.geo.canMoveToTarget(at, from, geoPolicy{}) {
					continue
				}
				winner, best = n, d
			}
		}
		if winner != nil {
			field = &from
			deadline = 2 * time.Minute
		}
	}
	if winner == nil {
		return nil
	}
	for entry, row := range f.entries {
		if row.Inputs[0].ID == 8869 && row.Outputs[0].ID == wanted {
			step := dialog(winner.data.ID, "Script ShadowWeapons", fmt.Sprintf("npc_%d_multisell %d", winner.id, list))
			step.shadowEntry, step.list, step.shadowField = entry, list, field
			return &courseTrip{actor: s, step: step, target: winner, until: now.Add(deadline)}
		}
	}
	return nil
}

func (s *play) finishShadow(n *npc, step courseStep, now time.Time) error {
	if s.shadowVendor != n.id || s.shadowList != step.list {
		return nil
	}
	wanted := s.shadowChoice()
	if wanted == 0 || s.count(wanted) != 0 || s.game.shadow.lists[step.list].entries[step.shadowEntry].Outputs[0].ID != wanted {
		return nil
	}
	if err := s.processAt(s.ctx, packet{0xa7}.ints(step.list, step.shadowEntry, 1), now); err != nil {
		return err
	}
	if item := s.findItem(wanted); item != nil && item.EquippedSlot < 0 {
		return s.processAt(s.ctx, packet{0x14}.ints(item.ObjectID, 0), now)
	}
	return nil
}
