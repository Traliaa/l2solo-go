// Adapted from CT0 0.1.27 Q00042–Q00044 and multisell 101. See NOTICE.
package interlude

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"l2solo/internal/gamedata"
	"l2solo/internal/storage"
)

type familyRoute struct {
	manager, recipient, level, weapon, piece, mapID, ticket int32
	mobs                                                    []int32
	entry, control, baby                                    int32
	file                                                    string
}

var familyRoutes = map[int32]*familyRoute{
	42: {30828, 30735, 25, 291, 7548, 7549, 7583, []int32{20068, 20266}, 2, 6648, 12780, "12780_Baby_Buffalo.xml.json"},
	44: {30827, 30505, 24, 168, 7552, 7553, 7585, []int32{20919, 20920, 20921}, 3, 6650, 12781, "12781_Baby_Kookaburra.xml.json"},
	43: {30829, 30097, 26, 220, 7550, 7551, 7584, []int32{20171, 20197}, 1, 6649, 12782, "12782_Baby_Cougar.xml.json"},
}

func familyHunt(id int32) int32 {
	switch id {
	case 20919, 20920, 20921:
		return 44
	case 20068, 20266:
		return 42
	case 20171, 20197:
		return 43
	}
	return 0
}

func (x *dwarfStep) family(r *familyRoute) {
	x.page = ""
	if x.action == "kill" {
		if x.stage == 2 && familyHunt(x.n) == x.q && x.count(r.piece) < 30 {
			x.swap(r.piece)
			if x.count(r.piece) == 30 {
				x.stage = 3
			}
		}
		return
	}
	if x.n == r.recipient {
		switch x.stage {
		case 4:
			x.page = wolfFile(x.n, 5)
			if x.action == wolfFile(x.n, 6) && x.has(r.mapID) {
				x.swap(-r.mapID)
				x.stage, x.page = 5, x.action
			}
		case 5:
			x.page = fmt.Sprintf("%d-06a.htm", x.n)
		}
		return
	}
	if x.n != r.manager {
		return
	}
	alt := func(i int32) string { return fmt.Sprintf("%d-%02da.htm", x.n, i) }
	switch x.stage {
	case 0:
		x.page = wolfFile(x.n, 0)
		if x.level < r.level {
			x.page = alt(0)
		} else if x.action == wolfFile(x.n, 1) {
			x.stage, x.page = 1, x.action
		}
	case 1:
		x.page = alt(1)
		if x.has(r.weapon) {
			x.page = wolfFile(x.n, 2)
			if x.action == wolfFile(x.n, 3) {
				x.swap(-r.weapon)
				x.stage, x.page = 2, x.action
			}
		}
	case 2:
		x.page = alt(3)
	case 3:
		x.page = wolfFile(x.n, 4)
		if x.action == wolfFile(x.n, 5) && x.count(r.piece) >= 30 {
			x.delta[r.piece] = -30
			x.swap(r.mapID)
			x.stage, x.page = 4, x.action
		}
	case 4:
		x.page = alt(5)
	case 5:
		x.page = wolfFile(x.n, 6)
		if x.action == wolfFile(x.n, 7) {
			x.swap(r.ticket)
			x.stage, x.page = -1, x.action
		}
	}
}

func (p *gamePack) loadFamily(root string, d *dwarfPack, q dwarfQuest, pages map[string]string, extra map[int32]bool) error {
	r := familyRoutes[q.id]
	for _, link := range [][3]int32{{r.manager, 0, 1}, {r.manager, 2, 3}, {r.manager, 4, 5}, {r.recipient, 5, 6}, {r.manager, 6, 7}} {
		if !hasBypass(pages[wolfFile(link[0], link[1])], "Script "+q.name+" "+wolfFile(link[0], link[2])) {
			return fmt.Errorf("quest %d missing link %v", q.id, link)
		}
	}
	for _, id := range append([]int32{r.manager, r.recipient}, r.mobs...) {
		extra[id] = true
	}
	for _, id := range []int32{r.weapon, r.piece, r.mapID, r.ticket} {
		if _, ok := p.defs[id]; !ok {
			item, err := p.readItem(root, id)
			if err != nil {
				return err
			}
			p.defs[id] = item
		}
	}
	if d.babies == nil {
		d.babies = map[int32]*petTemplate{}
	}
	w := new(petTemplate)
	if err := p.loadPet(root, r.control, r.baby, 25, r.file, w); err != nil {
		return fmt.Errorf("quest %d baby: %w", q.id, err)
	}
	d.babies[r.control] = w
	return nil
}

// Preserve the original one-based entry numbers, even for partial packs.
func (p *gamePack) loadTickets(root string, d *dwarfPack) error {
	raw, err := os.ReadFile(filepath.Join(root, "extra/multisell/101.xml.json"))
	if err != nil {
		return err
	}
	var list struct {
		NPCs []int32   `xml:"npcs>npc"`
		Rows []fishRow `xml:"item"`
	}
	if err = gamedata.DecodeDefinition(raw, &list); err != nil {
		return err
	}
	d.petManagers = map[int32]bool{}
	for _, id := range list.NPCs {
		d.petManagers[id] = true
	}
	var body packet
	for _, q := range []int32{43, 42, 44} {
		r := familyRoutes[q]
		if d.babies[r.control] == nil {
			continue
		}
		for _, group := range p.npcs {
			for _, n := range group {
				if n.data.ID == r.manager && (n.data.Type != "PetManager" || !hasBypass(n.data.pages[0], "npc_%objectId%_multisell 101")) {
					return fmt.Errorf("missing pet exchange menu %d", r.manager)
				}
			}
		}
		if !d.petManagers[r.manager] || len(list.Rows) < int(r.entry) {
			return fmt.Errorf("missing pet exchange %d", q)
		}
		row := list.Rows[r.entry-1]
		if len(row.Inputs) != 1 || len(row.Outputs) != 1 || row.Inputs[0].ID != r.ticket || row.Inputs[0].Count != 1 || row.Outputs[0].ID != r.control || row.Outputs[0].Count != 1 {
			return fmt.Errorf("invalid pet exchange %d", q)
		}
		out, in := p.defs[r.control], p.defs[r.ticket]
		body = body.ints(r.entry, 0, 0).bytes(1).short(1).short(1)
		body = body.short(uint16(r.control)).ints(out.mask).short(out.category).ints(1).zero(10)
		body = body.short(uint16(r.ticket)).short(in.category).ints(1).zero(10)
	}
	d.ticketList = append(packet{0xd0}.ints(101, 1, 1, 40, int32(len(d.babies))), body...)
	return nil
}

func (s *play) redeemPet(b []byte) error {
	n, d := s.serviceNPC(), s.game.dwarves
	if n == nil || d == nil || n != s.pageSource || s.petVendor != n.id || !d.petManagers[n.data.ID] || !s.ownsCharacter() || le.Uint32(b[9:]) != 1 {
		return s.send(packet{37})
	}
	var route *familyRoute
	for _, r := range familyRoutes {
		if r.entry == int32(le.Uint32(b[5:])) && d.babies[r.control] != nil {
			route = r
		}
	}
	if route == nil {
		return s.send(packet{37})
	}
	s.petVendor = 0
	err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
		if _, err := q.LockQuestActor(ctx, storage.LockQuestActorParams{ObjectID: s.actor.id, OwnerName: s.user}); err != nil {
			return err
		}
		stock, err := q.LockMarketBag(ctx, s.actor.id)
		if err != nil {
			return err
		}
		for _, v := range stock {
			if v.ItemID != route.ticket || v.EquippedSlot >= 0 {
				continue
			}
			if v.Quantity > 1 {
				if err := s.actor.checkQuestSlots(ctx, q, len(stock)+1); err != nil {
					return err
				}
			}
			if err := s.spend(ctx, q, &held{InterludeItem: v}, 1); err != nil {
				return err
			}
			return s.give(ctx, q, route.control, 1)
		}
		return errRefused
	})
	return s.exchangeResult(err)
}
