package interlude

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"time"

	"l2solo/internal/gamedata"
	"l2solo/internal/storage"
)

// The CT0 list uses one-based IDs, even when only some rows are enabled.
// AltBlacksmithUseRecipes=True consumes the recipe for every produced unit.
func (p *gamePack) loadPushkin(root string) error {
	r := p.repent
	var err error
	r.craftPage, err = pathHTML(filepath.Join(root, "data/html/common/crafting_01.htm"))
	if err != nil {
		return err
	}
	if !hasBypass(r.craftPage, "npc_%objectId%_multisell 1004") {
		return errors.New("missing smith link")
	}
	raw, err := os.ReadFile(filepath.Join(root, "extra/multisell/1004.xml.json"))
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
	if !slices.Contains(list.NPCs, int32(30300)) {
		return errors.New("missing Pushkin")
	}
	wanted := map[int32]int32{1878: 2135, 1879: 2136, 1880: 2137, 1881: 2138, 1886: 2141, 1887: 2142, 1892: 2147}
	r.forge = map[int32]fishRow{}
	var body packet
	for i, row := range list.Rows {
		if len(row.Outputs) != 1 {
			continue
		}
		out := row.Outputs[0]
		recipe := wanted[out.ID]
		if recipe == 0 {
			continue
		}
		if out.Count != 1 || len(row.Inputs) < 2 || row.Inputs[0].ID != recipe {
			return fmt.Errorf("invalid smith recipe %d", recipe)
		}
		delete(wanted, out.ID)
		for _, v := range append(slices.Clone(row.Inputs), out) {
			if v.ID <= 0 || v.ID > math.MaxUint16 || v.Count <= 0 {
				return errors.New("invalid smith ingredient")
			}
			if _, ok := p.defs[v.ID]; !ok {
				d, e := p.readItem(root, v.ID)
				if e != nil {
					return e
				}
				p.defs[v.ID] = d
			}
		}
		if !p.defs[out.ID].stackable {
			return errors.New("smith material must stack")
		}
		entry := int32(i + 1)
		r.forge[entry] = row
		d := p.defs[out.ID]
		body = body.ints(entry, 0, 0).bytes(1).short(1).short(uint16(len(row.Inputs)))
		body = body.short(uint16(out.ID)).ints(d.mask).short(d.category).ints(out.Count).zero(10)
		for _, v := range row.Inputs {
			body = body.short(uint16(v.ID)).short(p.defs[v.ID].category).ints(v.Count).zero(10)
		}
	}
	if len(wanted) != 0 {
		return errors.New("incomplete smith material list")
	}
	r.forgeList = append(packet{0xd0}.ints(1004, 1, 1, 40, int32(len(r.forge))), body...)
	return nil
}

func (s *play) pushkinChoose(b []byte) error {
	n := s.serviceNPC()
	if n == nil || n != s.pageSource || n.data.ID != 30300 || n.id != s.smith || !s.ownsCharacter() {
		return s.send(packet{37})
	}
	row, ok := s.game.repent.forge[int32(le.Uint32(b[5:]))]
	amount := int64(le.Uint32(b[9:]))
	if !ok || amount < 1 || amount > 10000 {
		return s.send(packet{37})
	}
	out := row.Outputs[0].ID
	cost := map[int32]int32{}
	for _, v := range row.Inputs {
		qty := int64(v.Count)*amount + int64(cost[v.ID])
		if qty > math.MaxInt32 {
			return s.send(packet{37})
		}
		cost[v.ID] = int32(qty)
	}
	slots := 80
	if s.selected.ClassID == 53 {
		slots = 100
	}
	weight := amount * int64(s.game.defs[out].weight)
	for _, v := range s.bag() {
		weight += int64(v.Quantity) * int64(v.def.weight)
	}
	for id, count := range cost {
		weight -= int64(count) * int64(s.game.defs[id].weight)
	}
	if weight > int64(s.base().maxLoad) || len(s.bag()) >= slots && s.findItem(out) == nil {
		return s.send(packet{37})
	}
	ctx, cancel := context.WithTimeout(s.ctx, 4*time.Second)
	defer cancel()
	tx, err := s.game.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var owner int32
	if err = tx.QueryRowContext(ctx, "SELECT object_id FROM interlude_characters WHERE object_id=$1 AND owner_name=$2 FOR UPDATE", s.actor.id, s.user).Scan(&owner); err != nil {
		return err
	}
	paid, err := s.spendMaterials(ctx, tx, cost)
	if err != nil {
		return err
	}
	if !paid {
		return s.send(packet{37})
	}
	if err = s.give(ctx, storage.New(tx), out, int32(amount)); err != nil {
		return s.exchangeResult(err)
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return s.exchangeResult(s.loadBags(ctx))
}
