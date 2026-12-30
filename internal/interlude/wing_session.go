package interlude

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"strings"
	"time"

	"l2solo/internal/storage"
)

var mimyuPositions = [3]point{{109816, 40854, -4640}, {108940, 41615, -4643}, {110395, 41625, -4642}}

// Replace the world instance when Mimyu teleports. Old pages cannot
// address a replacement, even if it has returned to the same location.
func (g *Game) currentMimyu(move *npc) *npc {
	w := &g.spirits
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.mimyu == nil {
		w.mimyu = g.wing.mimyu
	}
	if move != nil && w.mimyu == move {
		w.mimyuIndex = (w.mimyuIndex + 1) % 3
		w.next++
		w.mimyu = &npc{id: 0x28000000 + w.next, point: mimyuPositions[w.mimyuIndex], data: move.data, hp: 1, maxHP: 1}
	}
	return w.mimyu
}

func (s *play) wingDialog(cmd string) (bool, error) {
	if cmd != "Script" && !strings.HasPrefix(cmd, wingScript) {
		return false, nil
	}
	n := s.visible[s.target]
	if n == nil || n.data == nil || wingMenus[n.data.ID] == 0 {
		return false, nil
	}
	id := n.data.ID
	if cmd == "Script" && s.journal[420] == 0 && id != 30829 && id != 30747 {
		return false, nil
	}
	if !s.ownsCharacter() || n.id != s.target || n != s.serviceNPC() || n != s.pageSource || !hasBypass(s.page, cmd) {
		return true, s.send(packet{37})
	}
	if cmd == wingScript+"choose" || id == 30829 && cmd == wingScript+"talk" {
		cmd = "Script"
	}
	if id == 30747 {
		if s.game.currentMimyu(nil) != n {
			return true, s.send(packet{37})
		}
		if cmd == "Script" && wingCondition(s.journal[420]) < 4 {
			s.game.currentMimyu(n)
			s.page = ""
			return true, s.syncNPCs()
		}
	}
	e := wingEvent{npc: id, action: strings.TrimPrefix(cmd, wingScript)}
	switch e.action {
	case "30747-12.htm", "30747-13.htm", "30747-14.htm":
		e.roll = s.pathRoll(100)
		if e.action == "30747-14.htm" {
			e.bonus = s.pathRoll(20)
		}
	}
	return true, s.runWing(n, e)
}

func (s *play) wingKill(n *npc) error {
	id, stage := n.data.ID, s.journal[420]
	if !wingHunt(id) || stage != 2 && stage != 3 && stage != 4 && stage != 6 && stage != wingRepair {
		return nil
	}
	limit := 10
	if id >= 20589 {
		limit = 100
	}
	return s.runWing(n, wingEvent{npc: id, action: pathKill, roll: s.pathRoll(limit)})
}
func (s *play) wingState() (wingState, map[int32]int32) {
	w := wingState{stage: s.journal[420]}
	stock := map[int32]int32{}
	for _, v := range s.bag() {
		if v.ItemID >= 3816 && v.ItemID <= 3831 {
			w.items[v.ItemID-3816] = v.Quantity
		} else if v.EquippedSlot < 0 {
			stock[v.ItemID] += v.Quantity
		}
	}
	return w, stock
}

func (s *play) runWing(n *npc, e wingEvent) error {
	if !s.ownsCharacter() {
		return s.send(packet{37})
	}
	before, stock := s.wingState()
	r := before.resolve(e, s.base().level, stock)
	if r.wingState != before {
		ctx, cancel := context.WithTimeout(s.ctx, 5*time.Second)
		defer cancel()
		ok, err := s.applyWing(ctx, s.game.db, before, e, r)
		if err != nil {
			return err
		}
		if !ok {
			return s.send(packet{37})
		}
		if err = s.syncPathQuest(ctx, 420, r.stage, r.reward >= 3500 && r.reward <= 3502, e.action == pathAbort, r.sound); err != nil {
			return err
		}
	}
	if r.say != "" && n != nil {
		msg := packet{2}.ints(n.id, 0, 1000000+e.npc).text(r.say)
		s.game.broadcast(s.actor, n.location(), msg)
		return s.send(msg)
	}
	if n == nil || e.action == pathKill {
		return nil
	}
	if r.page == "" {
		return s.showPage(n, s.game.stories["noquest"])
	}
	return s.showPage(n, s.game.wing.pages[r.page])
}

// Re-evaluate the exact event after locking the owner and journal.
// The supporting materials are ordinary inventory, possibly in multiple
// stacks. Only the sixteen quest items participate in abandon/cleanup.
func (s *play) applyWing(ctx context.Context, db *sql.DB, before wingState, e wingEvent, want wingResult) (bool, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	c := characterKey{s.user, s.selected.ObjectID}
	var saved wingState
	var class, sp int32
	var xp int64
	if err = c.lockPath(ctx, tx, 420, 3816, &saved.stage, saved.items[:], &class, &xp, &sp, nil, nil); err != nil {
		return false, err
	}
	if saved != before || class != s.selected.ClassID {
		return false, nil
	}
	stock := map[int32]int32{}
	var stacks []held
	if len(want.cost) > 0 || before.stage == 7 && e.action != pathAbort {
		rows, err := tx.QueryContext(ctx, `SELECT object_id,item_id,quantity FROM interlude_items
 WHERE character_id=$1 AND equipped_slot=-1 AND item_id IN (1870,1871,1873,1875,2130,2131,3499,4038)
 ORDER BY object_id FOR UPDATE`, c.id)
		if err != nil {
			return false, err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var h held
			h.EquippedSlot = -1
			if err = rows.Scan(&h.ObjectID, &h.ItemID, &h.Quantity); err != nil {
				return false, err
			}
			stacks = append(stacks, h)
			stock[h.ItemID] += h.Quantity
		}
		if err = rows.Err(); err != nil {
			return false, err
		}
	}
	level := s.game.classes[class].atXP(xp).level
	r := saved.resolve(e, level, stock)
	if r.wingState == before || r.wingState != want.wingState || r.reward != want.reward || r.extra != want.extra || !maps.Equal(r.cost, want.cost) {
		return false, nil
	}
	q := storage.New(tx)
	for _, h := range stacks {
		count := min(r.cost[h.ItemID], h.Quantity)
		if count > 0 {
			if err = s.spend(ctx, q, &h, count); err != nil {
				return false, err
			}
			r.cost[h.ItemID] -= count
		}
	}
	for id, n := range r.cost {
		if n != 0 {
			return false, fmt.Errorf("missing material %d", id)
		}
	}
	if r.reward != 0 {
		if err = s.give(ctx, q, r.reward, 1); err != nil {
			return false, err
		}
	}
	if r.extra != 0 {
		amount := int32(1)
		if r.extra == 4038 {
			amount = 20
			// The player may already have several stacks. Compare their total.
			var total int32
			for _, item := range s.bag() {
				if item.ItemID == 4038 && item.EquippedSlot < 0 {
					total += item.Quantity
				}
			}
			if total != stock[4038] {
				return false, nil
			}
		}
		if err = s.give(ctx, q, r.extra, amount); err != nil {
			return false, err
		}
	}
	return c.commitPath(ctx, tx, 420, 3816, before.stage, r.stage, before.items[:], r.items[:], 0, 0)
}
