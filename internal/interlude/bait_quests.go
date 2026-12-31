// Adapted from CT0 Living Worlds 0.1.27 Q00027–Q00030 and Q00050–Q00053. See NOTICE.
package interlude

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"l2solo/internal/storage"
)

type baitRoute struct {
	delivery, prerequisite, level         int32
	fisherman, customer, monster          int32
	material, lure, chest, parcel, reward int32
}

var baitRoutes = [...]baitRoute{
	{27, 50, 27, 31570, 31434, 21026, 7621, 7610, 6500, 7625, 880},
	{28, 51, 36, 31572, 31442, 20552, 7622, 7611, 6503, 7626, 881},
	{29, 52, 48, 31574, 30909, 20573, 7623, 7612, 6507, 7627, 2455},
	{30, 53, 60, 31577, 30629, 20670, 7624, 7613, 6511, 7628, 916},
}

func baitFisherman(id int32) bool {
	for _, r := range baitRoutes {
		if r.fisherman == id {
			return true
		}
	}
	return false
}

func baitFor(q int32) *baitRoute {
	for i := range baitRoutes {
		r := &baitRoutes[i]
		if q == r.delivery || q == r.prerequisite {
			return r
		}
	}
	return nil
}

func (r *baitRoute) page(n, step int32) string { return fmt.Sprintf("%d-%02d.htm", n, step) }

func (r *baitRoute) checkPages(q dwarfQuest, pages map[string]string) error {
	links := [][3]int32{{r.fisherman, 1, 4}, {r.fisherman, 5, 7}, {r.customer, 1, 2}}
	if q.id == r.prerequisite {
		links = [][3]int32{{r.fisherman, 1, 3}, {r.fisherman, 4, 7}}
	}
	for _, l := range links {
		if !hasBypass(pages[r.page(l[0], l[1])], "Script "+q.name+" "+r.page(l[0], l[2])) {
			return fmt.Errorf("missing quest %d link at %d/%d", q.id, l[0], l[1])
		}
	}
	return nil
}

func (x *dwarfStep) baitQuest(r *baitRoute) {
	x.page = ""
	page := func(i int32) string { return r.page(x.n, i) }
	if x.q == r.prerequisite {
		if x.n != r.fisherman {
			return
		}
		switch x.action {
		case "talk":
			switch {
			case x.stage == 0 && x.level < r.level:
				x.page = page(2)
			case x.stage == 0:
				x.page = page(1)
			case x.stage == 2 && x.count(r.material) == 100:
				x.page = page(4)
			default:
				x.page = page(5)
			}
		case page(3):
			if x.stage == 0 && x.level >= r.level {
				x.stage, x.page = 1, page(3)
			}
		case page(7):
			if x.stage == 2 && x.count(r.material) == 100 {
				x.clear(r.material)
				x.delta[r.lure] = 4
				x.stage, x.page = -1, page(6)
			}
		}
		return
	}
	if x.n == r.customer {
		if x.stage != 2 {
			return
		}
		switch x.action {
		case "talk":
			x.page = page(1)
		case page(2):
			if x.has(r.parcel) {
				x.swap(-r.parcel, r.reward)
				x.stage, x.page = -1, page(2)
			} else {
				x.page = page(3)
			}
		}
		return
	}
	if x.n != r.fisherman {
		return
	}
	switch x.action {
	case "talk":
		switch {
		case x.stage == 2:
			x.page = page(9)
		case x.stage == 1 && x.has(r.chest):
			x.page = page(5)
		case x.stage == 1:
			x.page = page(6)
		case x.level < r.level:
			x.page = page(2)
		case !x.baitCompleted:
			x.page = page(3)
		default:
			x.page = page(1)
		}
	case page(4):
		if x.stage == 0 && x.level >= r.level && x.baitCompleted {
			x.stage, x.page = 1, page(4)
		}
	case page(7):
		if x.stage == 1 {
			if x.has(r.chest) && !x.has(r.parcel) {
				x.swap(-r.chest, r.parcel)
				x.stage, x.page = 2, page(7)
			} else {
				x.page = page(8)
			}
		}
	}
}

// Publish a fresh identity for each collection so an in-flight party kill
// cannot credit a later run after cancellation.
func (a *participant) rememberCollection(q, stage int32) {
	if q == 619 {
		if stage == 1 {
			// A recipe exchange leaves the current hunt active.
			a.relics.CompareAndSwap(nil, &sealRun{stage: stage})
		} else {
			a.relics.Store(nil)
		}
		return
	}
	if q == 118 {
		var run *sealRun
		if oathCrystals(stage) > 0 || oathCondition(stage) == 6 {
			run = &sealRun{stage: stage}
		}
		a.oath.Store(run)
		return
	}
	if q == 117 {
		var run *sealRun
		if stage == 7 {
			run = &sealRun{stage: stage}
		}
		a.ocean.Store(run)
		return
	}
	if q == 103 || q == 111 {
		var run *sealRun
		if stage > 0 {
			run = &sealRun{stage: stage}
		}
		if q == 111 {
			a.elrokian.Store(run)
		} else {
			a.craftsman.Store(run)
		}
		return
	}
	if q >= 34 && q <= 36 {
		var run *sealRun
		for _, d := range formalHunts {
			if d.quest == q && d.stage == stage {
				run = &sealRun{}
				break
			}
		}
		a.formal[q-34].Store(run)
		return
	}
	if q == 38 || q == 39 {
		var r *sealRun
		if q == 38 && (stage == 1 || stage == 6) || q == 39 && (stage == 2 || stage == 4) {
			r = &sealRun{stage: stage}
		}
		if q == 38 {
			a.fangs.Store(r)
		} else {
			a.invaders.Store(r)
		}
		return
	}
	if q == 32 {
		var run *sealRun
		if stage == 3 {
			run = &sealRun{}
		}
		a.herbs.Store(run)
		return
	}
	if q < 50 || q > 53 {
		return
	}
	var run *sealRun
	if stage == 1 {
		run = &sealRun{}
	}
	a.bait[q-50].Store(run)
}

func (s *play) baitKill(r *baitRoute) error {
	qid := r.prerequisite
	c := s.questRecipient(func(a *participant) *sealRun { return a.bait[qid-50].Load() })
	if c.run == nil || c.run.ready.Load() || s.pathRoll(100) >= 33 {
		return nil
	}
	return s.collectQuest(c, qid, r.material, 1, 100)
}

func (s *play) collectQuest(c sealCandidate, qid, material, from, limit int32) error {
	a, run := c.a, c.run
	if run == nil || run.ready.Load() {
		return nil
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	ready := false
	err := s.commitExchange(ctx, func(ctx context.Context, q *storage.Queries, _ *sql.Tx) error {
		if _, err := q.LockQuestActor(ctx, storage.LockQuestActorParams{ObjectID: a.id, OwnerName: a.owner}); err != nil {
			return err
		}
		current := a.herbs.Load()
		if qid == 111 {
			current = a.elrokian.Load()
			if a != s.actor {
				if r := a.roster(); r == nil || r != s.actor.roster() {
					return errRefused
				}
			}
		} else if qid >= 34 && qid <= 36 {
			current = a.formal[qid-34].Load()
		} else if qid == 38 {
			current = a.fangs.Load()
		} else if qid == 39 {
			current = a.invaders.Load()
		} else if qid != 32 {
			current = a.bait[qid-50].Load()
		}
		if current != run || run.ready.Load() || a.here.Load() == nil {
			return errRefused
		}
		var stock []storage.InterludeItem
		var err error
		if qid == 111 || qid == 38 || qid == 39 || qid == 32 || qid >= 34 && qid <= 36 {
			stock, err = q.LockMarketBag(ctx, a.id)
		} else {
			stock, err = q.LockDwarfStock(ctx, a.id)
		}
		if err != nil {
			return err
		}
		var count, object, other int32
		var parts [3]int32
		for _, v := range stock {
			if qid == 111 && from == 10 && v.ItemID >= 8770 && v.ItemID <= 8772 {
				parts[v.ItemID-8770] += v.Quantity
			}
			// Each invader objective pairs an even item ID with its successor.
			if qid == 39 && v.ItemID == material^1 {
				other += v.Quantity
			}
			if v.ItemID == material {
				count += v.Quantity
				object = v.ObjectID
			}
		}
		if qid == 111 || qid == 38 || qid == 39 || qid == 32 {
			slots := len(stock)
			if count == 0 {
				slots++
			}
			if err := a.checkQuestSlots(ctx, q, slots); err != nil {
				return err
			}
		}
		if count >= limit {
			return errRefused
		}
		ready = count == limit-1 && (qid != 39 || other == limit)
		if qid == 111 && from == 10 {
			if material < 8770 || material > 8772 {
				return errRefused
			}
			parts[material-8770]++
			ready = partsComplete(parts)
		}
		stage := from
		if ready {
			stage++
		}
		n, err := q.AdvanceCharacterQuest(ctx, storage.AdvanceCharacterQuestParams{OwnerName: a.owner, ObjectID: a.id, QuestID: qid, PreviousStage: from, NextStage: stage})
		if err != nil {
			return err
		}
		if n != 1 {
			return errRefused
		}
		if object == 0 {
			_, err = q.StoreInterludeLoot(ctx, storage.StoreInterludeLootParams{OwnerName: a.owner, ObjectID: a.id, TemplateID: material, Amount: 1})
		} else {
			_, err = q.AddInterludeStack(ctx, storage.AddInterludeStackParams{OwnerName: a.owner, CharacterID: a.id, ObjectID: object, ItemID: material, Amount: 1})
		}
		return err
	})
	if errors.Is(err, errRefused) {
		return nil
	}
	if err != nil {
		return err
	}
	if ready {
		run.ready.Store(true)
	}
	run.dirty.Store(true)
	a.lootDirty.Store(true)
	if a == s.actor {
		return s.syncPartyLoot()
	}
	return nil
}

// PlayerInventory.validateCapacityByItemId counts every item instance,
// including equipped gear. An existing herb stack uses no extra slot.
func (a *participant) checkQuestSlots(ctx context.Context, q *storage.Queries, slots int) error {
	limit := 80
	if a.questDwarf {
		limit = 100
	}
	if slots <= limit {
		return nil
	}
	gm, err := q.CharacterGM(ctx, storage.CharacterGMParams{ObjectID: a.id, OwnerName: a.owner})
	if err != nil {
		return err
	}
	if gm {
		limit = 250
	}
	if slots <= limit {
		return nil
	}
	skills, err := q.LearnedSkills(ctx, storage.LearnedSkillsParams{ObjectID: a.id, OwnerName: a.owner})
	if err != nil {
		return err
	}
	for _, v := range skills {
		if v.SkillID == 1372 && v.SkillLevel >= 1 && v.SkillLevel <= 8 {
			limit += 6 * int(v.SkillLevel)
		}
	}
	if slots > limit {
		return errRefused
	}
	return nil
}
