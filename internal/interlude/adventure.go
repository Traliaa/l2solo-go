// Adapted from CT0 Q00421_LittleWingsBigAdventure. See NOTICE.
package interlude

import (
	"context"
	"database/sql"
	"fmt"
	"math/bits"
	"strings"
	"time"

	"l2solo/internal/storage"
)

const pathHit = "petHit"
const fairyLeaf = 4325

// The low two bits encode Mimyu's introduction. Each tree adds one
// independent bit. 100 means the matching pet was presented for evolution.
func adventureCondition(stage int32) int32 {
	switch stage {
	case 1, 2:
		return 1
	case 63, 100:
		return 3
	}
	if stage >= 3 && stage < 63 && stage&3 == 3 {
		return 2
	}
	return 0
}

func (s *play) adventureDialog(cmd string) (bool, error) {
	n := s.visible[s.target]
	if n == nil || n.data == nil {
		return false, nil
	}
	id := n.data.ID
	if id != 30610 && id != 30747 {
		return false, nil
	}
	stage := s.journal[421]
	if cmd == "Script" {
		if stage == 0 && (id != 30610 || s.journal[420] > 0) {
			return false, nil
		}
	} else if !strings.HasPrefix(cmd, adventureScript) {
		return false, nil
	}
	if !s.ownsCharacter() || n.id != s.target || s.serviceNPC() != n || s.pageSource != n || !hasBypass(s.page, cmd) || id == 30747 && s.game.currentMimyu(nil) != n {
		return true, s.send(packet{37})
	}
	if cmd == "Script" && s.journal[420] > 0 {
		return true, s.showPage(n, `<html><body><a action="bypass `+wingScript+`choose">Little Wing</a><br><a action="bypass `+adventureScript+`choose">Little Wing's Big Adventure</a></body></html>`)
	}
	action := strings.TrimPrefix(cmd, adventureScript)
	if action == "choose" {
		action = "Script"
	}
	return true, s.runAdventure(n, action)
}

func (s *play) runAdventure(n *npc, action string) error {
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
	var stage, class, sp int32
	var xp int64
	var leaves [1]int32
	if err = c.lockPath(ctx, tx, 421, fairyLeaf, &stage, leaves[:], &class, &xp, &sp, nil, nil); err != nil {
		return err
	}
	if stage != s.journal[421] || class != s.selected.ClassID || leaves[0] != s.count(fairyLeaf) {
		return s.send(packet{37})
	}
	var control int32
	if stage > 0 {
		if err = tx.QueryRowContext(ctx, "SELECT control_id FROM interlude_adventure WHERE character_id=$1 FOR UPDATE", c.id).Scan(&control); err != nil {
			return err
		}
	}
	next, after := stage, leaves
	correct := s.pet.id != 0 && s.petControl == control && s.hasPetControl()
	var page int32
	switch {
	case action == pathAbort && stage > 0:
		next, after[0] = 0, 0
	case n == nil:
		return s.send(packet{37})
	case fairyTree(n.data.ID):
		if adventureCondition(stage) != 2 || !correct || action != pathHit || leaves[0] != 4-int32(bits.OnesCount32(uint32(stage>>2))) {
			return nil
		}
		next |= 1 << (n.data.ID - 27183)
		if next == stage {
			return nil
		}
		after[0]--
	case n.data.ID == 30610:
		switch {
		case stage > 0:
			page = 7
		case s.game.classes[class].atXP(xp).level < 45:
			page = 1
		default:
			flute, count, petXP, e := c.flute(ctx, tx)
			if e != nil {
				return e
			}
			switch {
			case count != 1:
				page = 2
			case petXP < int64(s.game.petFor(flute.ItemID).levels[55]["exp"]):
				page = 3
			case action == "Script":
				page = 4
			case action == "30610-06.htm" && leaves[0] == 0 && s.itemObject(flute.ItemID) == flute.ObjectID:
				if _, err = tx.ExecContext(ctx, "INSERT INTO interlude_adventure(character_id,control_id) VALUES($1,$2)", c.id, flute.ObjectID); err != nil {
					return err
				}
				next, page = 1, 5
			}
			if action == "30610-06.htm" && next == 0 {
				page = 6
			}
		}
	case n.data.ID == 30747:
		switch {
		case stage == 1 && action == "Script":
			next, page = 2, 1
		case stage == 2 && (action == "Script" || action == "30747-02.htm"):
			page = 2
			if s.pet.id != 0 {
				page = 3
			}
			if correct {
				page = 4
			}
		case stage == 2 && action == "30747-05.htm":
			page = 6
			if correct && leaves[0] == 0 {
				next, after[0], page = 3, 4, 5
			}
		case adventureCondition(stage) == 2:
			if action == "Script" {
				page = 7
				if stage > 3 {
					page = 11
				}
			} else {
				for i := int32(7); i <= 10; i++ {
					if action == wolfFile(30747, i) {
						page = i
					}
				}
			}
		case stage == 63 && action == "Script" && leaves[0] == 0:
			page = 12
			if s.pet.id != 0 {
				page = 14
			}
			if correct {
				next, page = 100, 13
			}
		case stage == 100 && action == "Script" && leaves[0] == 0:
			if correct {
				page = 15
				break
			}
			flute, count, petXP, e := c.flute(ctx, tx)
			if e != nil {
				return e
			}
			if count > 1 {
				page = 17
				break
			}
			if count != 1 || flute.ObjectID != control || petXP < int64(s.game.petFor(flute.ItemID).levels[55]["exp"]) {
				page = 18
				break
			}
			q := storage.New(tx)
			if err = s.spend(ctx, q, &flute, 1); err != nil {
				return err
			}
			reward, e := q.StoreInterludeLoot(ctx, storage.StoreInterludeLootParams{ObjectID: c.id, OwnerName: c.owner, TemplateID: flute.ItemID + 922, Amount: 1})
			if e != nil {
				return e
			}
			if _, err = tx.ExecContext(ctx, "INSERT INTO interlude_dragons(control_id,xp) VALUES($1,$2)", reward.ObjectID, petXP); err != nil {
				return err
			}
			next, page = 0, 16
		}
	}
	if next != stage {
		if next == 0 {
			if _, err = tx.ExecContext(ctx, "DELETE FROM interlude_adventure WHERE character_id=$1", c.id); err != nil {
				return err
			}
		}
		ok, e := c.commitPath(ctx, tx, 421, fairyLeaf, stage, next, leaves[:], after[:], 0, 0)
		if e != nil {
			return e
		}
		if !ok {
			return s.send(packet{37})
		}
		if e = s.syncPathQuest(ctx, 421, next, page == 16, action == pathAbort, action == pathHit && next != 63); e != nil {
			return e
		}
		if action == pathHit {
			for _, line := range []string{"Give me a Fairy Leaf...!", "Leave now, before you incur the wrath of the guardian ghost..."} {
				msg := packet{2}.ints(n.id, 0, 1000000+n.data.ID).text(line)
				s.game.broadcast(s.actor, n.location(), msg)
				if e = s.send(msg); e != nil {
					return e
				}
			}
			return nil
		}
	} else if err = tx.Rollback(); err != nil {
		return err
	}
	if n == nil {
		return nil
	}
	if page == 0 {
		return s.send(packet{37})
	}
	return s.showPage(n, s.game.wing.adventure[wolfFile(n.data.ID, page)])
}

func (c characterKey) flute(ctx context.Context, tx *sql.Tx) (held, int, int64, error) {
	var item held
	var xp int64
	rows, err := tx.QueryContext(ctx, `SELECT i.object_id,i.item_id,i.quantity,i.equipped_slot,COALESCE(d.xp,0)
 FROM interlude_items i LEFT JOIN interlude_dragons d ON d.control_id=i.object_id
 WHERE i.character_id=$1 AND i.item_id BETWEEN 3500 AND 3502 ORDER BY i.object_id FOR UPDATE OF i`, c.id)
	if err != nil {
		return item, 0, 0, err
	}
	defer func() { _ = rows.Close() }()
	count := 0
	for rows.Next() {
		if err = rows.Scan(&item.ObjectID, &item.ItemID, &item.Quantity, &item.EquippedSlot, &xp); err != nil {
			return item, 0, 0, err
		}
		if item.Quantity != 1 || item.EquippedSlot != -1 {
			return item, 0, 0, fmt.Errorf("invalid flute %d", item.ObjectID)
		}
		count++
	}
	return item, count, xp, rows.Err()
}
