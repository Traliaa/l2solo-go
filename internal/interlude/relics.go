// Adapted from CT0 0.1.27 Q00619_RelicsOfTheOldEmpire and Quest.java.
package interlude

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"l2solo/internal/storage"
)

var relicRecipes = []int32{6881, 6883, 6885, 6887, 6891, 6893, 6895, 6897, 6899, 7580}

func relicMob(id int32) bool {
	return id >= 21396 && id <= 21434 || id >= 21798 && id <= 21800 || id >= 18120 && id <= 18256
}

func (p *gamePack) loadRelics(root string, q dwarfQuest, pages map[string]string, extra map[int32]bool) error {
	for _, i := range []int32{1, 2, 3, 4, 6, 7, 8, 9, 10} {
		if pages[wolfFile(q.start, i)] == "" {
			return fmt.Errorf("missing relic page %d", i)
		}
	}
	for _, link := range [][2]int32{{1, 3}, {4, 8}, {4, 9}, {4, 10}, {6, 8}, {6, 10}, {7, 8}, {7, 10}} {
		if !hasBypass(pages[wolfFile(q.start, link[0])], "Script "+q.name+" "+wolfFile(q.start, link[1])) {
			return fmt.Errorf("missing relic link %v", link)
		}
	}
	extra[q.start] = true
	// Only static ImperialTomb.xml spawns. The encounter owns 18120–18256.
	for id := int32(21396); id <= 21434; id++ {
		if id != 21419 && id != 21433 {
			extra[id] = true
		}
	}
	for id := int32(21798); id <= 21800; id++ {
		extra[id] = true
	}
	return p.northernItems(root, append([]int32{7254, 7075}, relicRecipes...)...)
}

func (x *dwarfStep) relicsOfEmpire() {
	x.page = ""
	if x.n != 31538 {
		return
	}
	if x.stage == 0 {
		if x.level < 74 {
			x.page = "31538-02.htm"
			return
		}
		switch x.action {
		case "talk":
			x.page = "31538-01.htm"
		case "31538-03.htm":
			x.stage, x.page = 1, x.action
		}
		return
	}
	if x.stage != 1 {
		return
	}
	switch x.action {
	case "talk":
		switch {
		case x.count(7254) >= 1000:
			x.page = "31538-04.htm"
		case x.has(7075):
			x.page = "31538-06.htm"
		default:
			x.page = "31538-07.htm"
		}
	case "31538-08.htm":
		x.page = x.action
	case "31538-09.htm":
		if x.count(7254) < 1000 {
			x.page = "31538-06.htm"
			return
		}
		x.delta[7254] -= 1000
		x.swap(relicRecipes[x.roll(len(relicRecipes))])
		x.page = x.action
	case "31538-10.htm":
		x.stage, x.page = 0, x.action
	}
}

// Java draws first and checks the chosen player's distance afterwards.
// A distant winner does not give the killer a second chance.
func (s *play) relicRecipient(group *partyRoster) sealCandidate {
	var pool []sealCandidate
	if run := s.actor.relics.Load(); run != nil {
		c := sealCandidate{s.actor, run}
		if group == nil {
			return c
		}
		pool = append(pool, c, c, c)
	}
	if group != nil {
		for _, a := range group.members {
			if a != s.actor && a.roster() == group {
				if run := a.relics.Load(); run != nil {
					pool = append(pool, sealCandidate{a, run})
				}
			}
		}
	}
	if len(pool) == 0 {
		return sealCandidate{}
	}
	return pool[s.pathRoll(len(pool))]
}

func relicDrops(roll int) []int32 {
	if roll < 30 {
		return []int32{7254, 7075}
	}
	return []int32{7254}
}

type relicGrant struct {
	a     *participant
	count int
}

func (s *play) planRelic(n *npc) (*relicGrant, func(context.Context, *storage.Queries) error) {
	if !s.ownsCharacter() {
		return nil, nil
	}
	group := s.actor.roster()
	c := s.relicRecipient(group)
	a := c.a
	if a == nil || n.tomb != nil && !n.tomb.eligible(a) {
		return nil, nil
	}
	at := n.location()
	eligible := func() bool {
		if a.relics.Load() != c.run || a.roster() != group || s.actor.roster() != group {
			return false
		}
		here := a.here.Load()
		if here == nil {
			return false
		}
		from := here.point
		if a == s.actor {
			from = position(s.selected)
		}
		return distance3(from, at) <= float64(1500+a.questRadius+int(n.data.Radius.Value))
	}
	if !eligible() {
		return nil, nil
	}
	grant := &relicGrant{a: a}
	return grant, func(ctx context.Context, q *storage.Queries) error {
		stage, err := lockTombStage(ctx, q, a, 619)
		if err != nil {
			return err
		}
		if stage != 1 || !eligible() {
			return nil
		}
		stock, err := q.LockMarketBag(ctx, a.id)
		if err != nil {
			return err
		}
		slots := len(stock)
		for _, id := range relicDrops(s.pathRoll(100)) {
			var obj int32
			for _, v := range stock {
				if v.ItemID == id && v.EquippedSlot < 0 {
					obj = v.ObjectID
					break
				}
			}
			if obj != 0 {
				_, err = q.AddInterludeStack(ctx, storage.AddInterludeStackParams{OwnerName: a.owner, CharacterID: a.id, ObjectID: obj, ItemID: id, Amount: 1})
			} else {
				if err := a.checkQuestSlots(ctx, q, slots+1); err != nil {
					if errors.Is(err, errRefused) {
						continue
					}
					return err
				}
				_, err = q.StoreInterludeLoot(ctx, storage.StoreInterludeLootParams{OwnerName: a.owner, ObjectID: a.id, TemplateID: id, Amount: 1})
				slots++
			}
			if err != nil {
				return err
			}
			grant.count++
		}
		if !eligible() {
			return errRefused
		}
		return nil
	}
}

func (s *play) relicKill(n *npc) error {
	grant, write := s.planRelic(n)
	if write == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	err := s.commitExchange(ctx, func(ctx context.Context, q *storage.Queries, _ *sql.Tx) error { return write(ctx, q) })
	if errors.Is(err, errRefused) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.publishRelic(grant)
}
func (s *play) publishRelic(grant *relicGrant) error {
	if grant == nil || grant.count == 0 {
		return nil
	}
	a := grant.a
	a.lootDirty.Store(true)
	s.game.mu.Lock()
	for range grant.count {
		s.game.partySend(a, packet{0x98}.ints(0).text("ItemSound.quest_itemget").zero(24))
	}
	s.game.mu.Unlock()
	if a == s.actor {
		return s.syncPartyLoot()
	}
	return nil
}
