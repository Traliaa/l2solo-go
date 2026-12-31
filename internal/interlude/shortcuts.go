package interlude

import (
	"context"
	"log/slog"
	"time"

	"l2solo/internal/storage"
)

const shortcutSlots = 11 * 12

// Keep the same keys across classes. Never seed on login: an empty bar
// can be a deliberate player choice.
func starterShortcuts(t template) []storage.ListShortcutsRow {
	bar := []storage.ListShortcutsRow{
		{PositionID: 0, Kind: 3, TargetID: 2},  // Attack
		{PositionID: 3, Kind: 3, TargetID: 5},  // Pick Up
		{PositionID: 4, Kind: 3, TargetID: 1},  // Walk/Run
		{PositionID: 10, Kind: 3, TargetID: 0}, // Sit/Stand
	}
	var primary int32 = 1177 // Wind Strike
	if t.class == 49 {
		primary = 1001 // Soul Cry
	}
	for _, key := range []struct{ slot, id int32 }{
		{1, primary}, {2, 1216}, {8, 1321}, {9, 1322},
	} {
		for _, skill := range t.skills {
			if skill.ID == key.id && skill.Mode != "P" && !skill.disabled && skill.DisplayID > 0 && skill.DisplayLevel > 0 {
				bar = append(bar, storage.ListShortcutsRow{PositionID: key.slot, Kind: 2, TargetID: skill.DisplayID})
				break
			}
		}
	}
	return bar
}

// CT0 indexes slots across pages. Skill ranks come from the same list the
// client sees. A shortcut never grants the right to cast or use its target.
func (s *play) shortcutEntry(kind, slot, id int32, init bool, skills []skillDefinition) packet {
	if slot < 0 || slot >= shortcutSlots || id < 0 {
		return nil
	}
	p := packet{}.ints(kind, slot, id)
	switch kind {
	case 1:
		for _, i := range s.bag() {
			if i.ObjectID == id && id > 0 {
				p = p.ints(1)
				if init {
					p = p.ints(-1, 0, 0).short(0).short(0)
				}
				return p
			}
		}
	case 2:
		var rank int32
		for _, v := range skills {
			if id > 0 && v.DisplayID == id && v.Mode != "P" {
				rank = max(rank, v.DisplayLevel)
			}
		}
		if rank > 0 {
			return p.ints(rank).bytes(0).ints(1)
		}
	case 4:
		if id >= firstMacroID {
			return p.ints(1)
		}
	case 3:
		// Action zero is sit/stand.
		if id <= 65535 {
			return p.ints(1)
		}
	}
	return nil
}

func (s *play) shortcutInit(parent context.Context) (packet, error) {
	p := packet{0x45}.ints(0)
	if s.game.q == nil || s.worldBot || s.localMapBot {
		return p, nil
	}
	ctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()
	rows, err := s.game.q.ListShortcuts(ctx, storage.ListShortcutsParams{CharacterID: s.selected.ObjectID, OwnerName: s.user, ClassSlot: s.activeSlot})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return p, nil
	}
	skills := s.base().shownSkills()
	var n uint32
	for _, r := range rows {
		entry := s.shortcutEntry(r.Kind, r.PositionID, r.TargetID, true, skills)
		if entry != nil {
			p = append(p, entry...)
			n++
		}
	}
	le.PutUint32(p[1:], n)
	return p, nil
}

func (s *play) shortcutRequest(parent context.Context, b packet) error {
	fail := func() error { return s.send(packet{0x25}) }
	if s.selected == nil || s.game.q == nil || s.worldBot || s.localMapBot {
		return fail()
	}
	ctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()
	if b[0] == 0x35 {
		if len(b) != 5 {
			return fail()
		}
		slot := int32(le.Uint32(b[1:]))
		if slot < 0 || slot >= shortcutSlots {
			return fail()
		}
		err := s.game.q.DeleteShortcut(ctx, storage.DeleteShortcutParams{CharacterID: s.selected.ObjectID, OwnerName: s.user, ClassSlot: s.activeSlot, PositionID: slot})
		if err == nil {
			var p packet
			p, err = s.shortcutInit(ctx)
			if err == nil {
				return s.send(p)
			}
		}
	} else {
		if len(b) != 17 && len(b) != 21 {
			return fail()
		}
		kind, slot, id := int32(le.Uint32(b[1:])), int32(le.Uint32(b[5:])), int32(le.Uint32(b[9:]))
		entry := s.shortcutEntry(kind, slot, id, false, s.base().shownSkills())
		if entry == nil {
			return fail()
		}
		args := storage.SetShortcutParams{CharacterID: s.selected.ObjectID, OwnerName: s.user, ClassSlot: s.activeSlot, PositionID: slot, Kind: kind, TargetID: id}
		if kind == 4 {
			_, err := s.changeMacros(ctx, func(q *storage.Queries, book *macroBook) error {
				if book.index(id) < 0 {
					return errRefused
				}
				n, err := q.SetShortcut(ctx, args)
				if err == nil && n != 1 {
					return errRefused
				}
				return err
			})
			if err != nil {
				return fail()
			}
			return s.send(append(packet{0x44}, entry...))
		}
		n, err := s.game.q.SetShortcut(ctx, args)
		if err == nil && n == 1 {
			return s.send(append(packet{0x44}, entry...))
		}
	}
	slog.Warn("shortcut update failed", "character", s.selected.ObjectID, "server", s.game.server.ID)
	return fail()
}

// A rank change only refreshes existing bindings. The level is derived from
// the reloaded skill list, so no shortcut writes are needed.
func (s *play) refreshSkillShortcuts(skillID int32) error {
	if s.worldBot || s.localMapBot || s.game.q == nil {
		return nil
	}
	skills := s.base().shownSkills()
	var displayID int32
	for _, skill := range skills {
		if skill.ID == skillID && skill.Mode != "P" {
			displayID = skill.DisplayID
			break
		}
	}
	if displayID <= 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(s.ctx, 2*time.Second)
	defer cancel()
	rows, err := s.game.q.ListShortcuts(ctx, storage.ListShortcutsParams{CharacterID: s.selected.ObjectID, OwnerName: s.user, ClassSlot: s.activeSlot})
	if err != nil {
		// The purchase already committed. Login will restore the new rank.
		slog.Warn("shortcut rank refresh failed", "character", s.selected.ObjectID, "server", s.game.server.ID, "skill", skillID)
		return nil
	}
	for _, row := range rows {
		if row.Kind != 2 || row.TargetID != displayID {
			continue
		}
		entry := s.shortcutEntry(row.Kind, row.PositionID, displayID, false, skills)
		if entry != nil {
			if err := s.send(append(packet{0x44}, entry...)); err != nil {
				return err
			}
		}
	}
	return nil
}
