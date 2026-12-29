// Adapted from CT0 Q00422_RepentYourSins. See NOTICE.
package interlude

import (
	"context"
	"database/sql"
	"errors"
	"l2solo/internal/storage"
	"strings"
	"time"
)

type penanceState struct {
	stage, pk      int32
	items          [6]int32 // 4326..4331, including the unfinished manacles and manual.
	control, spent bool
}

func penanceRoute(level int32) int32 {
	switch {
	case level <= 20:
		return 0
	case level <= 30:
		return 1
	case level <= 40:
		return 2
	default:
		return 3
	}
}
func (p *penanceState) clear() {
	p.stage = 0
	p.items = [6]int32{}
	p.control = false
}
func (p *penanceState) judge(action string, level int32, ready, summoned bool, roll int32) int32 {
	switch action {
	case "Script":
		switch {
		case p.stage == 0:
			if p.pk < 1 {
				return 1
			}
			if p.spent {
				return 18
			}
			return 2
		case p.stage <= 9:
			return 7
		case p.stage <= 13:
			p.stage = 14
			p.items[5] = 1
			return 8
		case p.stage == 14:
			return 9
		case p.stage == 15:
			return 10
		case p.control:
			if ready {
				return 13
			}
			return 12
		default:
			return 18
		}
	case "Start":
		if p.stage == 0 && p.pk > 0 && !p.spent && !p.control {
			p.stage = penanceRoute(level) + 2
			return p.stage + 1
		}
	case "30981-17.htm":
		if p.stage == 16 && p.spent {
			return 17
		}
	case "30981-19.htm":
		if (p.stage == 0 || p.stage == 16) && p.pk > 0 && p.spent && !p.control {
			p.stage = 16
			return 19
		}
	case "30981-11.htm":
		if p.pk > 0 && !p.control && (p.stage == 15 && p.items[4] == 1 || p.stage == 16 && p.spent) {
			if p.stage == 15 {
				p.items[4] = 0
			} else {
				p.spent = false
			}
			p.stage = 16
			p.control = true
			return 11
		}
	case "Pk":
		if p.stage != 16 || !p.control || !ready || p.spent {
			return 0
		}
		if summoned {
			return 16
		}
		if roll < 0 || roll >= 10 {
			return 0
		}
		p.pk = max(0, p.pk-roll-1)
		p.control = false
		p.spent = true
		if p.pk == 0 {
			p.clear()
			return 15
		}
		return 14
	case "Quit":
		if p.spent && (p.stage == 16 || p.stage == 0) {
			p.clear()
			return 20
		}
	}
	return 0
}

func (p *penanceState) route(id int32, kill bool) int32 {
	for i, r := range repentRoutes {
		stage := int32(i) + 2
		if kill {
			if id == r.mob && p.stage == stage+4 && p.items[i] < r.limit {
				p.items[i]++
			}
			continue
		}
		if id != r.contact {
			continue
		}
		switch p.stage {
		case stage:
			p.stage += 4
			return 1
		case stage + 4:
			if p.items[i] < r.limit {
				return 2
			}
			p.items[i] = 0
			p.stage += 4
			return 3
		case stage + 8:
			return 4
		}
	}
	return 0
}

func (s *play) repentDialog(cmd string) (bool, error) {
	n := s.visible[s.target]
	if n == nil || n.data == nil {
		return false, nil
	}
	id := n.data.ID
	if cmd == "Script" {
		if id != blackJudge {
			stage := s.journal[422]
			if stage == 0 {
				return false, nil
			}
			match := id == 30300 && stage >= 14
			for i, r := range repentRoutes {
				if id == r.contact && stage >= 2 && stage <= 13 && (stage-2)%4 == int32(i) {
					match = true
				}
			}
			if !match {
				return false, nil
			}
		}
	} else if id != blackJudge || !strings.HasPrefix(cmd, repentScript) {
		return false, nil
	}
	if !s.ownsCharacter() || n.id != s.target || n != s.serviceNPC() || n != s.pageSource || !hasBypass(s.page, cmd) {
		return true, s.send(packet{37})
	}
	return true, s.runRepent(n, strings.TrimPrefix(cmd, repentScript))
}

func (s *play) runRepent(n *npc, action string) error {
	if !s.ownsCharacter() {
		return s.send(packet{37})
	}
	ctx, cancel := context.WithTimeout(s.ctx, 4*time.Second)
	defer cancel()
	tx, err := s.game.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	c := characterKey{s.user, s.actor.id}
	var before penanceState
	var class, sp int32
	var xp int64
	if err = c.lockPath(ctx, tx, 422, 4326, &before.stage, before.items[:], &class, &xp, &sp, nil, nil); err != nil {
		return err
	}
	if before.stage != s.journal[422] || class != s.selected.ClassID {
		return s.send(packet{37})
	}
	if err = tx.QueryRowContext(ctx, "SELECT pk_kills FROM interlude_characters WHERE object_id=$1", c.id).Scan(&before.pk); err != nil {
		return err
	}
	level := s.game.classes[class].atXP(xp).level
	var control, spent held
	var ready bool
	if action != pathKill {
		control, spent, ready, err = s.readManacles(ctx, tx)
		if err != nil {
			return err
		}
		before.control = control.ObjectID != 0
		before.spent = spent.ObjectID != 0
	}
	next := before
	var page int32
	switch {
	case action == pathAbort && before.stage > 0:
		next.clear()
	case n == nil:
		return s.send(packet{37})
	case n.data.ID == blackJudge:
		var roll int32
		if action == "Pk" && !s.sinEater() {
			roll = int32(s.pathRoll(10))
		}
		page = next.judge(action, level, ready, s.sinEater(), roll)
	case n.data.ID == 30300:
		if next.stage == 14 && next.items[5] == 1 {
			ok, e := s.spendMaterials(ctx, tx, repentMaterials)
			if e != nil {
				return e
			}
			page = 2
			if ok {
				next.items[5], next.items[4], next.stage, page = 0, 1, 15, 1
			}
		} else if next.control || next.spent || next.items[4] > 0 {
			page = 3
		}
	default:
		page = next.route(n.data.ID, action == pathKill)
	}
	if before != next {
		if err = s.savePenance(ctx, tx, c, before, next, control, spent, level); err != nil {
			return err
		}
		s.selected.PkKills = next.pk
		if before.control && !next.control && s.sinEater() {
			if err = s.dismissPet(); err != nil {
				return err
			}
		}
		sound := page == 11
		if action == pathKill {
			idx := before.stage - 6
			sound = next.items[idx] < repentRoutes[idx].limit
		}
		if err = s.syncPathQuest(ctx, 422, next.stage, page == 15, action == pathAbort || action == "Quit", sound); err != nil {
			return err
		}
	} else if err = tx.Rollback(); err != nil {
		return err
	}
	if n == nil || action == pathKill {
		return nil
	}
	if page == 0 {
		return s.send(packet{37})
	}
	return s.showPage(n, s.game.repent.pages[wolfFile(n.data.ID, page)])
}

func (s *play) readManacles(ctx context.Context, tx *sql.Tx) (held, held, bool, error) {
	var control, spent held
	var ready bool
	rows, err := tx.QueryContext(ctx, `SELECT i.object_id,i.item_id,i.quantity,i.equipped_slot,COALESCE(e.initial_level,0),COALESCE(e.xp,0)
 FROM interlude_items i LEFT JOIN interlude_sin_eaters e ON e.control_id=i.object_id
 WHERE i.character_id=$1 AND i.item_id IN (4425,4426) ORDER BY i.object_id FOR UPDATE OF i`, s.actor.id)
	if err != nil {
		return control, spent, false, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var h held
		var level int32
		var xp int64
		if err = rows.Scan(&h.ObjectID, &h.ItemID, &h.Quantity, &h.EquippedSlot, &level, &xp); err != nil {
			return control, spent, false, err
		}
		if h.EquippedSlot != -1 || h.Quantity != 1 || control.ObjectID != 0 || spent.ObjectID != 0 {
			return control, spent, false, errors.New("invalid penitent manacles")
		}
		if h.ItemID == manacles {
			control = h
			ready = level > 0 && xp >= int64(s.game.repent.pet.levels[level]["next"])
		} else {
			spent = h
		}
	}
	return control, spent, ready, rows.Err()
}

func (s *play) savePenance(ctx context.Context, tx *sql.Tx, c characterKey, before, next penanceState, control, spent held, level int32) error {
	q := storage.New(tx)
	if before.control && !next.control {
		if err := s.spendExceptControl(ctx, q, &control, 1, true); err != nil {
			return err
		}
	}
	if before.spent && !next.spent {
		if err := s.spend(ctx, q, &spent, 1); err != nil {
			return err
		}
	}
	if !before.control && next.control {
		h, err := q.StoreInterludeLoot(ctx, storage.StoreInterludeLootParams{ObjectID: c.id, OwnerName: c.owner, TemplateID: manacles, Amount: 1})
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO interlude_sin_eaters(control_id,initial_level,xp) VALUES($1,$2,$3)", h.ObjectID, level, s.game.repent.pet.levels[level]["exp"]); err != nil {
			return err
		}
	}
	if !before.spent && next.spent {
		if err := s.give(ctx, q, spentManacles, 1); err != nil {
			return err
		}
	}
	if before.pk != next.pk {
		if _, err := tx.ExecContext(ctx, "UPDATE interlude_characters SET pk_kills=$2 WHERE object_id=$1", c.id, next.pk); err != nil {
			return err
		}
	}
	// BeginCharacterQuest starts at 1. The first client-visible stage is 2–5 or 16.
	if before.stage == 0 {
		rows, err := q.BeginCharacterQuest(ctx, storage.BeginCharacterQuestParams{OwnerName: c.owner, ObjectID: c.id, QuestID: 422})
		if err != nil {
			return err
		}
		if rows != 1 {
			return errRefused
		}
		before.stage = 1
	}
	_, err := c.commitPath(ctx, tx, 422, 4326, before.stage, next.stage, before.items[:], next.items[:], 0, 0)
	return err
}

// Lock all material stacks before spending the first one.
func (s *play) spendMaterials(ctx context.Context, tx *sql.Tx, cost map[int32]int32) (bool, error) {
	ids := make([]int32, 0, len(cost))
	for id := range cost {
		ids = append(ids, id)
	}
	rows, err := tx.QueryContext(ctx, `SELECT object_id,item_id,quantity FROM interlude_items WHERE character_id=$1 AND equipped_slot=-1
 AND item_id =ANY($2::integer[]) ORDER BY object_id FOR UPDATE`, s.actor.id, ids)
	if err != nil {
		return false, err
	}
	defer func() { _ = rows.Close() }()
	var stacks []held
	total := map[int32]int64{}
	for rows.Next() {
		var h held
		h.EquippedSlot = -1
		if err = rows.Scan(&h.ObjectID, &h.ItemID, &h.Quantity); err != nil {
			return false, err
		}
		stacks = append(stacks, h)
		total[h.ItemID] += int64(h.Quantity)
	}
	if err = rows.Err(); err != nil {
		return false, err
	}
	for id, n := range cost {
		if total[id] < int64(n) {
			return false, nil
		}
		total[id] = int64(n)
	}
	q := storage.New(tx)
	for _, h := range stacks {
		amount := min(int64(h.Quantity), total[h.ItemID])
		if amount > 0 {
			if err = s.spend(ctx, q, &h, int32(amount)); err != nil {
				return false, err
			}
			total[h.ItemID] -= amount
		}
	}
	return true, nil
}
