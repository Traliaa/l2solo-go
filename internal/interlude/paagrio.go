// Adapted from Living Worlds 0.1.27 CT0 Q00004_LongLiveThePaagrioLord. See NOTICE.
package interlude

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"l2solo/internal/storage"
)

const paagrio = "Q00004_LongLiveThePaagrioLord"
const nakusin = 30578
const club = 4

// The array index is the offset from quest item 1541.
var giftNPCs = [...]int32{30566, 30585, 30562, 30560, 30559, 30587}

func (p *gamePack) loadPaagrio(root, dir string) error {
	path := filepath.Join(dir, paagrio)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	for _, key := range []string{"30578-00", "30578-01", "30578-02", "30578-03", "30578-04", "30578-05", "30578-06", "30585-01", "30585-02"} {
		b, err := os.ReadFile(filepath.Join(path, key+".htm"))
		if err != nil {
			return err
		}
		if len(b) == 0 {
			return fmt.Errorf("empty quest 4 page %s", key)
		}
		p.stories[key] = string(b)
	}
	for _, id := range []int32{club, 1541, 1542, 1543, 1544, 1545, 1546} {
		d, err := p.readItem(root, id)
		if err != nil {
			return err
		}
		p.defs[id] = d
	}
	return nil
}

func (s *play) paagrioTalk(npc, level, race int32, event string) storyStep {
	stage := s.journal[4]
	if stage == -1 {
		return storyPage("alreadycompleted")
	}
	if stage == 0 && npc == nakusin {
		switch {
		case race != 3:
			return storyPage("30578-00")
		case level < 2:
			return storyPage("30578-01")
		case event == "30578-03":
			return storyStep{page: event, next: 1}
		default:
			return storyPage("30578-02")
		}
	}
	if npc == nakusin && stage == 1 && event == "30578-05" {
		return storyPage(event)
	}
	if event != "" || stage < 1 || stage > 2 {
		return storyPage("noquest")
	}
	count := 0
	var gift int32
	for i, donor := range giftNPCs {
		id := int32(1541 + i)
		if s.count(id) > 0 {
			count++
		}
		if donor == npc {
			gift = id
		}
	}
	if npc == nakusin {
		if stage == 2 && count == len(giftNPCs) {
			return storyStep{page: "30578-06", next: -1, give: club, amount: 1}
		}
		return storyPage("30578-04")
	}
	if gift == 0 {
		return storyPage("noquest")
	}
	// The 0.1.27 script routes all donors through the same two page keys.
	if s.count(gift) > 0 {
		return storyPage("30585-02")
	}
	if stage != 1 {
		return storyPage("noquest")
	}
	next := int32(1)
	if count == len(giftNPCs)-1 {
		next = 2
	}
	return storyStep{page: "30585-01", next: next, give: gift, amount: 1}
}

// Called after the quest row update locks this character's progress. The first
// five gifts keep stage 1, so a stage comparison alone cannot reject stale bags.
func (s *play) checkCollectionBag(ctx context.Context, q *storage.Queries, id, next int32) error {
	first := int32(1541)
	if id == 5 {
		first = bolterList
	}
	rows, err := q.ListInterludeItems(ctx, s.user)
	if err != nil {
		return err
	}
	var gifts [len(giftNPCs)]*held
	for _, row := range rows {
		i := row.ItemID - first
		if row.CharacterID != s.selected.ObjectID || i < 0 || i >= int32(len(gifts)) {
			continue
		}
		if gifts[i] != nil || row.Quantity != 1 || row.EquippedSlot >= 0 {
			return errRefused
		}
		gifts[i] = &held{InterludeItem: row}
	}
	for i, gift := range gifts {
		item := first + int32(i)
		// At turn-in Bolter needs the list and four supplies. Brunon already took the socks.
		required := id == 4 || item != bolterSocks
		if (gift != nil) != (s.count(item) > 0) || next == -1 && (gift != nil) != required || s.journal[id] == 0 && gift != nil {
			return errRefused
		}
		if next <= 0 && gift != nil {
			if err := s.spend(ctx, q, gift, 1); err != nil {
				return err
			}
		}
	}
	return nil
}
