// Adapted from CT0 0.1.27 Q00117_TheOceanOfDistantStars. See NOTICE.
package interlude

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"l2solo/internal/storage"
	"time"
)

func checkNorthernPages(q dwarfQuest, pages map[string]string, required []string, links [][2]string) error {
	for _, file := range required {
		if pages[file] == "" {
			return fmt.Errorf("quest %d missing %s", q.id, file)
		}
	}
	for _, edge := range links {
		if pages[edge[1]] == "" || !hasBypass(pages[edge[0]], "Script "+q.name+" "+edge[1]) {
			return fmt.Errorf("quest %d missing transition %s to %s", q.id, edge[0], edge[1])
		}
	}
	return nil
}

func (x *dwarfStep) oceanStars() {
	if x.stage < 0 || x.stage > 10 {
		return
	}
	if x.stage == 0 {
		if x.n != 32053 {
			return
		}
		switch {
		case x.level < 39:
			x.page = "32053-00.htm"
		case x.action == "32053-02.htm":
			x.stage = 1
		default:
			x.page = "32053-01.htm"
		}
		return
	}
	if x.action == "talk" {
		var page int32
		switch x.n {
		case 32053:
			page = [...]int32{0, 2, 2, 3, 4, 5, 6, 6, 6, 6, 6}[x.stage]
		case 32055:
			page = [...]int32{0, 1, 2, 2, 2, 2, 2, 2, 2, 3, 5}[x.stage]
		case 32052:
			page = [...]int32{0, 0, 1, 2, 2, 2, 3, 4, 5, 6, 6}[x.stage]
		case 32076:
			if x.stage == 4 {
				page = 1
			} else if x.stage > 4 {
				page = 3
			}
		case 32054:
			if x.stage == 10 {
				page = 1
			}
		}
		if page != 0 {
			x.page = wolfFile(x.n, page)
		}
		return
	}
	next := [...]struct{ npc, page int32 }{{}, {32055, 2}, {32052, 2}, {32053, 4}, {32076, 2}, {32053, 6}, {32052, 4}, {}, {32052, 6}, {32055, 4}, {32054, 3}}
	step := next[x.stage]
	if step.npc == 0 || x.n != step.npc || x.action != wolfFile(x.n, step.page) {
		return
	}
	switch x.stage {
	case 4:
		x.swap(8488)
	case 8:
		// The Java killer can be a different player. takeItems is best effort.
		if x.has(8495) {
			x.swap(-8495)
		}
	case 9:
		if x.has(8488) {
			x.swap(-8488)
		}
	case 10:
		x.xp, x.stage = 63591, -1
		return
	}
	x.stage++
}

func questInRange(a *participant, n *npc) bool {
	h := a.here.Load()
	return h != nil && distance3(h.point, n.location()) <= float64(1500+a.questRadius+int(n.data.Radius.Value))
}

func lockQuestPair(ctx context.Context, q *storage.Queries, a, b *participant) error {
	if a.id > b.id {
		a, b = b, a
	}
	lock := func(p *participant) error {
		_, err := q.LockQuestActor(ctx, storage.LockQuestActorParams{ObjectID: p.id, OwnerName: p.owner})
		return err
	}
	if err := lock(a); err != nil {
		return err
	}
	if a != b {
		return lock(b)
	}
	return nil
}

// Java gives the star to the killer, but advances the selected party member.
// Keep both effects in a single transaction, locking players in ID order.
func (s *play) oceanKill(n *npc) error {
	c := s.weightedRecipient(n, func(a *participant) *sealRun { return a.ocean.Load() })
	if c.run == nil || !questInRange(s.actor, n) {
		return nil
	}
	if s.count(8495) == 0 && s.pathRoll(100) >= 20 {
		return nil
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	err := s.commitExchange(ctx, func(ctx context.Context, q *storage.Queries, _ *sql.Tx) error {
		if err := lockQuestPair(ctx, q, s.actor, c.a); err != nil {
			return err
		}
		if c.a.ocean.Load() != c.run || c.run.ready.Load() || !questInRange(c.a, n) || !questInRange(s.actor, n) {
			return errRefused
		}
		if c.a != s.actor {
			if r := s.actor.roster(); r == nil || r != c.a.roster() {
				return errRefused
			}
		}
		bag, err := q.LockMarketBag(ctx, s.actor.id)
		if err != nil {
			return err
		}
		have := false
		for _, v := range bag {
			if v.ItemID == 8495 {
				have = true
				break
			}
		}
		if !have {
			if s.count(8495) != 0 {
				return errRefused
			}
			if err := s.actor.checkQuestSlots(ctx, q, len(bag)+1); err != nil {
				return err
			}
			if err := s.give(ctx, q, 8495, 1); err != nil {
				return err
			}
		}
		updated, err := q.AdvanceCharacterQuest(ctx, storage.AdvanceCharacterQuestParams{ObjectID: c.a.id, OwnerName: c.a.owner, QuestID: 117, PreviousStage: 7, NextStage: 8})
		if err != nil {
			return err
		}
		if updated != 1 {
			return errRefused
		}
		return nil
	})
	if errors.Is(err, errRefused) {
		return nil
	}
	if err != nil {
		return err
	}
	c.run.ready.Store(true)
	c.run.dirty.Store(true)
	c.a.lootDirty.Store(true)
	s.actor.lootDirty.Store(true)
	return s.syncPartyLoot()
}
