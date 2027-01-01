// CT0 custom/ShadowWeapons and MultiSellChoose. The packet names a row,
// never the weapon, its lifetime or the coupon to be charged.
package interlude

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

	"l2solo/internal/storage"
)

func (s *play) shadowMenu() (string, int32) {
	d, c := s.count(8869) > 0, s.count(8870) > 0
	switch {
	case d && c:
		return "exchange_both.html", 306893003
	case d:
		return "exchange_d.html", 306893001
	case c:
		return "exchange_c.html", 306893002
	default:
		return "exchange_no.html", 0
	}
}

func (s *play) shadowService(n *npc) bool {
	// 30508 occurs only in the D XML list, not in the script's NPCS.
	return s.game.shadow != nil && n != nil && n == s.pageSource && n.data.ID != 30508 && s.ownsCharacter() && n == s.serviceNPC()
}

func (s *play) shadowTalk(n *npc) error {
	s.shadowVendor, s.shadowList = 0, 0
	if !s.shadowService(n) || !hasBypass(s.page, "Script ShadowWeapons") {
		return s.send(packet{37})
	}
	page, list := s.shadowMenu()
	for id, f := range s.game.shadow.lists {
		if (list == 0 || id == list) && f != nil && slices.Contains(f.NPCs, n.data.ID) {
			return s.showPage(n, s.game.shadow.pages[page])
		}
	}
	return s.send(packet{37})
}

func (s *play) shadowOffer(n *npc, list int32) *fishExchange {
	if !s.shadowService(n) || list == 0 || !hasBypass(s.page, fmt.Sprintf("npc_%d_multisell %d", n.id, list)) {
		return nil
	}
	_, current := s.shadowMenu()
	f := s.game.shadow.lists[list]
	if list != current || f == nil || !slices.Contains(f.NPCs, n.data.ID) {
		return nil
	}
	return f
}

func (s *play) shadowOpen(n *npc, list int32) error {
	s.shadowVendor, s.shadowList = 0, 0
	f := s.shadowOffer(n, list)
	if f == nil || len(f.list) == 0 {
		return s.send(packet{37})
	}
	s.shadowVendor, s.shadowList = n.id, list
	return s.send(slices.Clone(f.list))
}

func (s *play) shadowChoose(b []byte) error {
	// Consume this opening even on rejection. A second coupon requires
	// a fresh list request, including after a lost response.
	vendor, list := s.shadowVendor, s.shadowList
	s.shadowVendor, s.shadowList = 0, 0
	if vendor == 0 || len(b) != 13 || b[0] != 0xa7 || int32(le.Uint32(b[1:])) != list || le.Uint32(b[9:]) != 1 {
		return s.send(packet{37})
	}
	n := s.visible[s.target]
	if n == nil || n.id != vendor {
		return s.send(packet{37})
	}
	f := s.shadowOffer(n, list)
	if f == nil {
		return s.send(packet{37})
	}
	row := f.entries[int32(le.Uint32(b[5:]))]
	if len(row.Inputs) != 1 || len(row.Outputs) != 1 || row.Inputs[0].Count != 1 || row.Outputs[0].Count != 1 {
		return s.send(packet{37})
	}
	in, out := row.Inputs[0].ID, row.Outputs[0].ID
	minutes := s.game.shadow.minutes[out]
	coupon := s.findItem(in)
	if (in != 8869 && in != 8870) || coupon == nil || coupon.Quantity < 1 || minutes <= 0 || s.game.defs[out].stackable {
		return s.send(packet{37})
	}
	slots := 80
	if s.base().race == 4 {
		slots = 100
	}
	if len(s.bag()) >= slots || !s.canReceivePile(&pile{item: out, count: 1}) {
		return s.send(packet{37})
	}
	err := s.exchangeTx(func(ctx context.Context, q *storage.Queries, tx *sql.Tx) error {
		if err := s.spend(ctx, q, coupon, 1); err != nil {
			return err
		}
		var weapon storage.InterludeItem
		if err := s.giveWithReceipt(ctx, q, out, 1, &weapon); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO interlude_shadow_weapons(object_id,minutes) VALUES($1,$2)", weapon.ObjectID, minutes)
		return err
	})
	return s.exchangeResult(err)
}
