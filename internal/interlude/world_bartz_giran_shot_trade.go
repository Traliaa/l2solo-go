package interlude

import (
	"context"
	"os"
	"slices"
	"time"
)

func (t *worldTrio) shotTradeEnabled(s *play) bool {
	return !t.qa && bartzStallsEnabled(t.g) && os.Getenv("L2SOLO_BARTZ_SHOT_TRADE") == "1" && t.giranQuoter(s)
}

// ShotTrade.shot and grade. Require the actual CT0 handler as well as
// the template: 2509 is ordinary SpS, 3947 is blessed, both no-grade.
func tradeShotGrade(id int32, d itemDef) (byte, bool) {
	g, ok := shotGrade[d.grade]
	if !ok && d.grade != "" && d.grade != "NONE" {
		return 0, false
	}
	switch d.handler {
	case "SoulShots":
		return g, id == [...]int32{1835, 1463, 1464, 1465, 1466, 1467}[g]
	case "SpiritShot":
		return g, id == 2509+int32(g)
	case "BlessedSpiritShot":
		return g, id == 3947+int32(g)
	}
	return 0, false
}

// ShotTrade.reserve. Without a verified weapon there is no evidence
// that any grade is obsolete. Reserve a full pouch for every active-grade
// stack, including ordinary and blessed magic charges.
func (t *worldTrio) tradeShotQuantity(s *play, v held) int32 {
	id := v.ItemID
	grade, valid := tradeShotGrade(id, v.def)
	if !valid || v.def.shotSkill <= 0 || s.actor.roster() != nil || s.actor.pendingInvite.Load() ||
		t.clanPlans.run != nil && slices.Contains(t.clanPlans.run.members[:], s.actor.id) {
		return 0
	}
	p := s.shotPouch()
	if p.cost <= 0 {
		return 0
	}
	var weapon *held
	for i, h := range s.bag() {
		if h.EquippedSlot != 7 {
			continue
		}
		if weapon != nil || h.CharacterID != s.actor.id || h.ObjectID <= 0 || h.Quantity != 1 || h.def.slot != 7 || h.def.nonCombatRod {
			return 0
		}
		weapon = &s.bag()[i]
	}
	if weapon == nil {
		return 0
	}
	reserve := int32(0)
	if shotGrade[weapon.def.grade] == grade || p.preferred == id || slices.Contains(s.shots.auto[:], id) || slices.Contains(s.shots.loaded[:], id) {
		reserve = 3000 // ShotPouch.MAX
	}
	if v.Quantity < reserve+20 {
		return 0
	}
	return min(100, v.Quantity-reserve)
}

// A receipt remains relevant after logout, cooldown expiry or leaving
// the clan. Check all proposed shot stacks in one indexed lookup, only
// immediately before the store opens. Never wait on SQL under Game.mu.
func (t *worldTrio) confirmedShotObjects(s *play, ids [5]int32, now time.Time) map[int32]bool {
	if t.g.db == nil || s.ctx == nil || t.giranStalls.shotChecked.Equal(now) {
		return nil
	}
	t.giranStalls.shotChecked = now
	ctx, cancel := context.WithTimeout(s.ctx, 100*time.Millisecond)
	defer cancel()
	rows, err := t.g.db.QueryContext(ctx, `SELECT object_id FROM public.bot_clan_issues
WHERE actor=$1 AND object_id IN ($2,$3,$4,$5,$6)`, s.actor.id, ids[0], ids[1], ids[2], ids[3], ids[4])
	if err != nil {
		return nil
	}
	allowed := map[int32]bool{}
	for _, id := range ids {
		if id > 0 {
			allowed[id] = true
		}
	}
	for rows.Next() {
		var id int32
		if err = rows.Scan(&id); err != nil {
			break
		}
		delete(allowed, id)
	}
	if rows.Close() != nil || err != nil || rows.Err() != nil {
		return nil
	}
	return allowed
}

func (t *worldTrio) confirmShotLots(s *play, lines []goodsLine, now time.Time) []goodsLine {
	var ids [5]int32
	n := 0
	for _, l := range lines {
		if t.g.defs[l.item].shot() != 0 && n < len(ids) {
			ids[n] = l.object
			n++
		}
	}
	if n == 0 {
		return lines
	}
	allowed := t.confirmedShotObjects(s, ids, now)
	out := make([]goodsLine, 0, len(lines))
	for _, l := range lines {
		if t.g.defs[l.item].shot() != 0 {
			if !allowed[l.object] || l.qty < 20 || l.enchant != 0 {
				continue
			}
			v := s.marketItem(l.object, l.qty, 0)
			if v == nil || v.ItemID != l.item || !t.giranStackAllowed(s, *v, now) || t.tradeShotQuantity(s, *v) < l.qty {
				continue
			}
		}
		out = append(out, l)
	}
	return out
}
