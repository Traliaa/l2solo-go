package interlude

import (
	"context"

	"l2solo/internal/storage"
)

const formalMask = 0x020000

func (b bag) dressed() bool {
	for i := range b {
		if b[i].EquippedSlot == 10 && b[i].def.mask == formalMask {
			return true
		}
	}
	return false
}

// CT0 only sends 1604 for an active skill that reached the dress check.
// RequestMagicSkillUse tries a display ID after the real ID lookup fails.
// RequestExMagicSkillUseGround only accepts the actual skill ID.
func (s *play) formalSkillBlocked(id int32, ground bool) bool {
	if id <= 0 {
		return false
	}
	skills := s.base().shownSkills()
	var match *skillDefinition
	for i := range skills {
		d := &skills[i]
		if d.ID == id {
			match = d
			break
		}
		if !ground && d.DisplayID == id {
			match = d
		}
	}
	if match == nil || match.Mode == "P" {
		return false
	}
	return ground || match.Mode != "T" || s.mount == 0
}

func dressConflict(slot int32) bool {
	switch slot {
	case 6, 7, 8, 9, 11, 12:
		return true
	}
	return false
}

// Lock the entire loadout before clearing multiple slots. Refuse a stale
// client snapshot instead of removing items equipped by another session.
func (s *play) changeDress(ctx context.Context, q *storage.Queries, putOn bool) error {
	id := s.selected.ObjectID
	rows, err := q.LockMarketBag(ctx, id)
	if err != nil {
		return err
	}
	b := s.bag()
	if len(b) != len(rows) {
		return errRefused
	}
	for i, v := range rows {
		if v != b[i].InterludeItem {
			return errRefused
		}
	}
	for _, v := range rows {
		if putOn && dressConflict(v.EquippedSlot) || !putOn && v.EquippedSlot == 10 {
			n, err := q.ClearInterludeSlot(ctx, storage.ClearInterludeSlotParams{OwnerName: s.user, CharacterID: id, EquippedSlot: v.EquippedSlot})
			if err != nil {
				return err
			}
			if n != 1 {
				return errRefused
			}
		}
	}
	return nil
}
