// Adapted from CT0 0.1.27 Q00620_FourGoblets and FourSepulchers.onKill.
// The encounter itself owns admission, wave progression and boss spawning.
package interlude

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"l2solo/internal/storage"
)

func (p *gamePack) loadGoblets(root string, d *dwarfPack, pages map[string]string, name string) error {
	for i := int32(1); i <= 26; i++ {
		f := wolfFile(31453, i)
		if pages[f] == "" {
			return fmt.Errorf("quest 620 missing %s", f)
		}
	}
	for _, link := range [][2]string{{"11", "13"}, {"15", "15a"}, {"15a", "16"}, {"17", "18"}, {"21", "21a"}, {"26", "26a"}} {
		if !hasBypass(pages["31453-"+link[0]+".htm"], "Script "+name+" 31453-"+link[1]+".htm") {
			return fmt.Errorf("quest 620 missing link at %s", link[0])
		}
	}
	var doc struct {
		Zones []struct {
			ID    int32 `xml:"id,attr"`
			Min   int32 `xml:"minZ,attr"`
			Max   int32 `xml:"maxZ,attr"`
			Nodes []struct {
				X int32 `xml:"X,attr"`
				Y int32 `xml:"Y,attr"`
			} `xml:"node"`
		} `xml:"zone"`
	}
	if err := readExtraDefinition(root, "zones/custom_script.xml", &doc); err != nil {
		return err
	}
	// Great Sages is 200224, Judges is 200223 in FourSepulchers.java.
	for i, id := range []int32{200221, 200222, 200224, 200223} {
		for _, z := range doc.Zones {
			if z.ID != id {
				continue
			}
			area := territory{Min: z.Min, Max: z.Max}
			for _, node := range z.Nodes {
				area.Nodes = append(area.Nodes, xy{node.X, node.Y})
			}
			d.sepulchers[i] = area
		}
		if len(d.sepulchers[i].Nodes) < 3 || d.sepulchers[i].Min >= d.sepulchers[i].Max {
			return fmt.Errorf("invalid sepulcher zone %d", id)
		}
	}
	if len(d.managers) > 0 {
		if err := p.loadFirstRoom(root, d); err != nil {
			return err
		}
	}
	return p.northernItems(root, 7255, 7256, 7257, 7258, 7259, 7261, 7262)
}

func (x *dwarfStep) fourGoblets() {
	x.page = ""
	if x.n != 31453 {
		return
	}
	all := x.has(7256, 7257, 7258, 7259)
	if x.stage == 0 && x.level < 74 {
		x.page = "31453-12.htm"
		return
	}
	if x.action == "talk" {
		switch x.stage {
		case 0:
			x.page = "31453-01.htm"
		case 1:
			x.page = "31453-14.htm"
			if all {
				x.page = "31453-15.htm"
			}
		case 2:
			x.page = "31453-17.htm"
		}
		return
	}
	// dwarfDialog checked the exact current page, speaker and command.
	if !strings.HasPrefix(x.action, "31453-") || !strings.HasSuffix(x.action, ".htm") {
		return
	}
	switch x.action {
	case "31453-13.htm":
		if x.stage != 0 {
			return
		}
		x.stage = 1
	case "31453-16.htm":
		if x.stage != 1 {
			return
		}
		if !all || x.has(7262) {
			x.page = "31453-14.htm"
			return
		}
		x.clear(7256, 7257, 7258, 7259)
		x.swap(7262)
		x.stage = 2
	case "31453-18.htm":
		if x.stage != 1 && x.stage != 2 {
			return
		}
		x.stage = 0
	}
	x.page = x.action
}

// These IDs are the wave-seven bosses in FourSepulchers.xml.
func sepulcherGoblet(boss int32) int32 {
	switch boss {
	case 25346:
		return 7256
	case 25342:
		return 7257
	case 25339:
		return 7258
	case 25349:
		return 7259
	}
	return 0
}

func gobletMember(killer, a *participant, group *partyRoster, from point) bool {
	if group == nil || killer.roster() != group || a.roster() != group {
		return false
	}
	here := a.here.Load()
	return here != nil && distance3(from, here.point) <= float64(1500+killer.questRadius+a.questRadius)
}

func canReceiveGoblet(stage, item int32, stock []storage.InterludeItem) bool {
	if stage != 1 && stage != 2 {
		return false
	}
	for _, v := range stock {
		if v.ItemID == 7262 || v.ItemID == item {
			return false
		}
	}
	return true
}

func lockTombStage(ctx context.Context, q *storage.Queries, a *participant, id int32) (int32, error) {
	if _, err := q.LockQuestActor(ctx, storage.LockQuestActorParams{ObjectID: a.id, OwnerName: a.owner}); err != nil {
		return 0, err
	}
	rows, err := q.CharacterQuests(ctx, storage.CharacterQuestsParams{ObjectID: a.id, OwnerName: a.owner})
	if err != nil {
		return 0, err
	}
	for _, row := range rows {
		if row.QuestID == id {
			return row.Stage, nil
		}
	}
	return 0, nil
}

// The caller owns a single transaction. Order locks independently of party
// leadership and discard all pending notifications on a failed grant.
func gobletBatch(ctx context.Context, members []*participant, grant func(*participant) (bool, error)) ([]*participant, error) {
	ordered := slices.Clone(members)
	slices.SortFunc(ordered, func(a, b *participant) int { return cmp.Compare(a.id, b.id) })
	var granted []*participant
	for i, a := range ordered {
		if i > 0 && ordered[i-1].id == a.id {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		ok, err := grant(a)
		if err != nil {
			return nil, err
		}
		if ok {
			granted = append(granted, a)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return granted, nil
}

func (s *play) awardGoblets(item int32) error {
	group := s.actor.roster()
	if group == nil || !s.ownsCharacter() || item < 7256 || item > 7259 {
		return nil
	}
	from := position(s.selected)
	if !s.game.dwarves.sepulchers[item-7256].includes(from) {
		return nil
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	var granted []*participant
	err := s.commitExchange(ctx, func(ctx context.Context, q *storage.Queries, _ *sql.Tx) error {
		var err error
		granted, err = s.grantGoblets(ctx, q, item, group, from, nil)
		return err
	})
	if errors.Is(err, errRefused) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, a := range granted {
		a.lootDirty.Store(true)
		s.game.mu.Lock()
		s.game.partySend(a, packet{0x98}.ints(0).text("ItemSound.quest_middle").zero(24))
		s.game.mu.Unlock()
	}
	return s.syncPartyLoot()
}

func (s *play) grantGoblets(ctx context.Context, q *storage.Queries, item int32, group *partyRoster, from point, room *tombRoom) ([]*participant, error) {
	var err error
	var granted []*participant
	granted, err = gobletBatch(ctx, group.members, func(a *participant) (bool, error) {
		if room != nil && !room.eligible(a) || !gobletMember(s.actor, a, group, from) {
			return false, nil
		}
		stage, err := lockTombStage(ctx, q, a, 620)
		if err != nil || stage != 1 && stage != 2 {
			return false, err
		}
		stock, err := q.LockMarketBag(ctx, a.id)
		if err != nil {
			return false, err
		}
		if !canReceiveGoblet(stage, item, stock) {
			return false, nil
		}
		if err := a.checkQuestSlots(ctx, q, len(stock)+1); err != nil {
			if errors.Is(err, errRefused) {
				return false, nil
			}
			return false, err
		}
		_, err = q.StoreInterludeLoot(ctx, storage.StoreInterludeLootParams{OwnerName: a.owner, ObjectID: a.id, TemplateID: item, Amount: 1})
		return err == nil, err
	})
	if err != nil {
		return nil, err
	}
	for _, a := range granted {
		if room != nil && !room.eligible(a) || !gobletMember(s.actor, a, group, from) {
			return nil, errRefused
		}
	}
	return granted, nil
}
