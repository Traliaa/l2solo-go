package interlude

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// CT0 0.1.27 NPC passives with actual resistance operations. Several other
// skills have a resistance name but no operation in this datapack.
type elementalPassive struct {
	element int32
	ranks   [5]int32
}
type elementalTable map[int32]elementalPassive

func readElementalTable(root string) (elementalTable, error) {
	specs := map[int32]struct {
		element  int32
		op, stat string
	}{
		4333: {5, "add", "darkRes"}, 4336: {5, "sub", "darkRes"},
		4422: {5, "add", "darkRes"}, 4423: {4, "add", "holyRes"},
		4430: {1, "add", "waterRes"}, 4433: {4, "add", "holyRes"},
	}
	out := elementalTable{}
	for _, lo := range []int{4300, 4400} {
		var batch struct {
			Skills []struct {
				ID     int32  `xml:"id,attr"`
				Levels int    `xml:"levels,attr"`
				Mode   string `xml:"operateType"`
				Target string `xml:"targetType"`
				Tables []struct {
					Name   string `xml:"name,attr"`
					Values string `xml:",chardata"`
				} `xml:"table"`
				Effects []passiveNode `xml:"effects>effect"`
			} `xml:"skill"`
		}
		path := filepath.Join(root, "data/stats/skills", fmt.Sprintf("%05d-%05d.xml", lo, lo+99))
		if err := readDataXML(path, &batch); err != nil {
			return nil, err
		}
		for _, d := range batch.Skills {
			spec, ok := specs[d.ID]
			if !ok {
				continue
			}
			v := elementalPassive{element: spec.element}
			bad := fmt.Errorf("invalid CT0 elemental passive %d", d.ID)
			if _, dup := out[d.ID]; dup || d.Mode != "P" || d.Target != "SELF" || d.Levels != len(v.ranks) || len(d.Effects) != 1 || d.Effects[0].Attrs["name"] != "Buff" {
				return nil, bad
			}
			var ref string
			for _, op := range d.Effects[0].Children {
				if op.Attrs["stat"] != spec.stat {
					continue
				}
				if ref != "" || op.Tag.Local != spec.op {
					return nil, bad
				}
				ref = strings.TrimSpace(op.Text)
			}
			if !strings.HasPrefix(ref, "#") {
				return nil, bad
			}
			var fields []string
			for _, table := range d.Tables {
				if table.Name == ref {
					if fields != nil {
						return nil, bad
					}
					fields = strings.Fields(table.Values)
				}
			}
			if len(fields) != len(v.ranks) {
				return nil, bad
			}
			for i, s := range fields {
				raw, err := strconv.ParseUint(s, 10, 16)
				if err != nil {
					return nil, bad
				}
				v.ranks[i] = int32(raw)
				if spec.op == "sub" {
					v.ranks[i] = -v.ranks[i]
				}
			}
			out[d.ID] = v
		}
	}
	if len(out) != len(specs) {
		return nil, fmt.Errorf("incomplete CT0 elemental passives: %d of %d", len(out), len(specs))
	}
	return out, nil
}

// NPC templates may be shared between many spawns. Rebuild, never add to
// previous results. The last occurrence of a skill ID sets its rank.
func (table elementalTable) bind(d *npcData) error {
	var resistance [6]int32
	for i, r := range d.SkillList {
		v, ok := table[r.ID]
		if !ok {
			continue
		}
		rank, err := strconv.Atoi(r.Level)
		if err != nil || rank < 1 || rank > len(v.ranks) {
			return fmt.Errorf("NPC %d skill %d invalid rank %q", d.ID, r.ID, r.Level)
		}
		last := true
		for _, other := range d.SkillList[i+1:] {
			if other.ID == r.ID {
				last = false
				break
			}
		}
		if last {
			resistance[v.element] += v.ranks[rank-1]
		}
	}
	d.elementDefence = resistance
	return nil
}
