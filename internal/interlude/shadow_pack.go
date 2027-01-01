// Living Worlds CT0 0.1.27 custom/ShadowWeapons and MultisellData.
package interlude

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"strconv"
	"strings"
	"unicode/utf8"
)

type shadowPack struct {
	pages   map[string]string
	lists   map[int32]*fishExchange
	minutes map[int32]int32
}

// Only the optional script directory enables this feature. A partial
// installation must not expose an exchange with an incomplete price list.
func (p *gamePack) loadShadowWeapons(root string) error {
	dir := filepath.Join(root, "data/scripts/custom/ShadowWeapons")
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	pack := &shadowPack{pages: map[string]string{}, lists: map[int32]*fishExchange{}, minutes: map[int32]int32{}}
	defs := itemDefs{}
	for i, name := range []string{"exchange_no.html", "exchange_d.html", "exchange_c.html", "exchange_both.html"} {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		if len(raw) == 0 || len(raw) > 8000 || !utf8.Valid(raw) {
			return fmt.Errorf("invalid shadow page %s", name)
		}
		pack.pages[name] = string(raw)
		if i == 0 {
			continue
		}
		id := 306893000 + int32(i)
		if !strings.Contains(string(raw), fmt.Sprintf("npc_%%objectId%%_multisell %d\"", id)) {
			return fmt.Errorf("missing shadow exchange %d in %s", id, name)
		}
		f := &fishExchange{}
		if err := readExtraDefinition(root, fmt.Sprintf("multisell/%d.xml", id), f); err != nil {
			return err
		}
		if len(f.NPCs) == 0 || len(f.Rows) != [...]int{0, 9, 10, 19}[i] {
			return fmt.Errorf("incomplete shadow exchange %d", id)
		}
		if err := p.buildShadowList(root, id, f, pack, defs); err != nil {
			return err
		}
		pack.lists[id] = f
	}
	if p.defs == nil {
		p.defs = itemDefs{}
	}
	for id, d := range defs {
		p.defs[id] = d
	}
	p.shadow = pack
	return nil
}

// Preserve the XML order, especially the different C-grade sequence in
// the combined list. A non-stackable weapon cannot use the fishing flag.
func (p *gamePack) buildShadowList(root string, id int32, f *fishExchange, pack *shadowPack, defs itemDefs) error {
	f.entries = make(map[int32]fishRow, len(f.Rows))
	seen := map[int32]bool{}
	body := packet{0xd0}.ints(id, 1, 1, 40, int32(len(f.Rows)))
	for i, row := range f.Rows {
		entry := int32(i + 1)
		if len(row.Inputs) != 1 || len(row.Outputs) != 1 || row.Inputs[0].Count != 1 || row.Outputs[0].Count != 1 {
			return fmt.Errorf("invalid shadow exchange %d row %d", id, entry)
		}
		in, out := row.Inputs[0].ID, row.Outputs[0].ID
		grade := "D"
		switch {
		case in == 8869 && id != 306893002 && out >= 8821 && out <= 8829:
		case in == 8870 && id != 306893001 && (out >= 8926 && out <= 8934 || out == 8937):
			grade = "C"
		default:
			return fmt.Errorf("invalid shadow coupon %d for %d in %d", in, out, id)
		}
		if seen[out] {
			return fmt.Errorf("duplicate shadow weapon %d in %d", out, id)
		}
		seen[out] = true
		if _, ok := defs[in]; !ok {
			d, err := p.readItem(root, in)
			if err != nil {
				return err
			}
			if !d.stackable || d.kind != 4 {
				return fmt.Errorf("invalid shadow coupon %d", in)
			}
			defs[in] = d
		}
		if _, ok := defs[out]; !ok {
			batch, err := p.itemBatch(root, out)
			if err != nil {
				return err
			}
			d, err := batch.lookup(root, out)
			if err != nil {
				return err
			}
			if d.kind != 0 || d.slot != 7 || d.stackable || d.grade != grade || !d.temporary || !d.noTrade || !d.noDrop || !d.noSale {
				return fmt.Errorf("invalid shadow weapon %d", out)
			}
			for _, item := range batch.Items {
				if item.ID != out {
					continue
				}
				for _, a := range item.Sets {
					if a.Key != "duration" {
						continue
					}
					n, err := strconv.ParseInt(a.Value, 10, 32)
					if err != nil || n <= 0 || pack.minutes[out] != 0 {
						return fmt.Errorf("invalid shadow duration %d", out)
					}
					pack.minutes[out] = int32(n)
				}
			}
			if pack.minutes[out] == 0 {
				return fmt.Errorf("missing shadow duration %d", out)
			}
			defs[out] = d
		}
		f.entries[entry] = row
		body = body.ints(entry, 0, 0).bytes(0).short(1).short(1)
		body = body.short(uint16(out)).ints(defs[out].mask).short(defs[out].category).ints(1).zero(10)
		body = body.short(uint16(in)).short(defs[in].category).ints(1).zero(10)
	}
	f.list = body
	return nil
}
