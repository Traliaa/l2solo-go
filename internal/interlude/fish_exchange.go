// CT0 MultisellData and MultiSellChoose. Limit list 009 to the exchanges
// yielding fishing proofs. Keep the original entry IDs, including any gaps.
package interlude

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"l2solo/internal/gamedata"
	"l2solo/internal/storage"
)

const fishingProof int32 = 7609

type fishRow struct {
	Inputs  []craftItem `xml:"ingredient"`
	Outputs []craftItem `xml:"production"`
}
type fishExchange struct {
	angling *fishingData
	NPCs    []int32   `xml:"npcs>npc"`
	Rows    []fishRow `xml:"item"`
	entries map[int32]fishRow
	list    packet
}

func (p *gamePack) loadFishing(root, dir string) error {
	var f fishExchange
	if p.report.JSONFiles > 0 {
		raw, err := os.ReadFile(filepath.Join(root, "extra/multisell/009.xml.json"))
		if err != nil {
			return err
		}
		if err = gamedata.DecodeDefinition(raw, &f); err != nil {
			return err
		}
	} else if err := readDataXML(filepath.Join(root, "data/multisell/009.xml"), &f); err != nil {
		return err
	}
	f.entries = map[int32]fishRow{}
	var body packet
	for i, r := range f.Rows {
		if len(r.Outputs) != 1 || r.Outputs[0].ID != fishingProof {
			continue
		}
		if len(r.Inputs) != 1 {
			return fmt.Errorf("unsupported proof entry %d", i+1)
		}
		in, out := r.Inputs[0], r.Outputs[0]
		if in.ID <= 0 || in.ID == out.ID || in.Count <= 0 || out.Count <= 0 {
			return fmt.Errorf("invalid proof entry %d", i+1)
		}
		for _, item := range []craftItem{in, out} {
			d, err := p.readItem(root, item.ID)
			if err != nil {
				return err
			}
			if !d.stackable || item.ID > math.MaxUint16 {
				return fmt.Errorf("unexpected proof exchange item %d", item.ID)
			}
			p.defs[item.ID] = d
		}
		entry := int32(i + 1)
		f.entries[entry] = r
		d := p.defs[out.ID]
		body = body.ints(entry, 0, 0).bytes(1).short(1).short(1)
		body = body.short(uint16(out.ID)).ints(d.mask).short(d.category).ints(out.Count).zero(10)
		body = body.short(uint16(in.ID)).short(p.defs[in.ID].category).ints(in.Count).zero(10)
	}
	if len(f.entries) == 0 || len(f.entries) > 40 {
		return fmt.Errorf("invalid fishing proof list size %d", len(f.entries))
	}
	f.list = append(packet{0xd0}.ints(9, 1, 1, 40, int32(len(f.entries))), body...)
	found := false
	for _, group := range p.npcs {
		for _, n := range group {
			if n.data.Type != "Fisherman" || !slices.Contains(f.NPCs, n.data.ID) {
				continue
			}
			if err := n.data.loadPagesFrom(dir, "fisherman"); err != nil {
				return err
			}
			if !strings.Contains(n.data.pages[0], "npc_%objectId%_multisell 009") {
				return fmt.Errorf("missing fishing exchange page %d", n.data.ID)
			}
			found = true
		}
	}
	if !found {
		return fmt.Errorf("no spawned fishing guild member")
	}
	p.fishing = &f
	return p.loadAngling(root, dir)
}
func (s *play) openFish(n *npc) error {
	f := s.game.fishing
	if f == nil || !slices.Contains(f.NPCs, n.data.ID) {
		return s.send(packet{37})
	}
	s.fishVendor = n.id
	return s.send(slices.Clone(f.list))
}

func (s *play) sellFish(b []byte) error {
	n := s.serviceNPC()
	f := s.game.fishing
	if len(b) != 13 || f == nil || n == nil || s.fishVendor != n.id || n.data.Type != "Fisherman" || le.Uint32(b[1:]) != 9 {
		s.fishVendor = 0
		return s.send(packet{37})
	}
	r, ok := f.entries[int32(le.Uint32(b[5:]))]
	amount := int64(le.Uint32(b[9:]))
	if !ok || amount < 1 || amount > 10000 {
		s.fishVendor = 0
		return s.send(packet{37})
	}
	in := r.Inputs[0]
	cost, gain := amount*int64(in.Count), amount*int64(r.Outputs[0].Count)
	if cost > int64(s.count(in.ID)) || gain > math.MaxInt32-int64(s.count(fishingProof)) {
		return s.send(packet{37})
	}
	slots := 80
	if s.selected.ClassID == 53 {
		slots = 100
	}
	weight := gain * int64(s.game.defs[fishingProof].weight)
	for _, v := range s.bag() {
		weight += int64(v.Quantity) * int64(v.def.weight)
	}
	if weight > int64(s.base().maxLoad) || len(s.bag()) >= slots && s.findItem(fishingProof) == nil {
		return s.send(packet{37})
	}
	err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
		if err := s.spend(ctx, q, s.findItem(in.ID), int32(cost)); err != nil {
			return err
		}
		return s.give(ctx, q, fishingProof, int32(gain))
	})
	return s.exchangeResult(err)
}
