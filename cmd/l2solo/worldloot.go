package main

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"l2solo/internal/gamedata"
)

type lootItem struct {
	ID     string `xml:"id,attr" json:"id"`
	Min    string `xml:"min,attr" json:"min"`
	Max    string `xml:"max,attr" json:"max"`
	Chance string `xml:"chance,attr" json:"chance"`
}

type lootFile struct {
	NPCs []struct {
		ID    string `xml:"id,attr"`
		Lists struct {
			Tables []struct {
				XMLName xml.Name
				Entries []struct {
					XMLName xml.Name
					lootItem
					Items []lootItem `xml:"item"`
				} `xml:",any"`
			} `xml:",any"`
		} `xml:"dropLists"`
	} `xml:"npc"`
}

type lootOdds struct {
	Item        lootItem `json:"-"`
	Group       int      `json:"group,omitempty"`
	GroupChance string   `json:"groupChance,omitempty"`
	Base        string   `json:"baseChance,omitempty"`
	Java        string   `json:"javaChance,omitempty"`
}
type lootKey struct{ source, code string }
type lootTable map[string][]lootOdds
type lootIndex map[lootKey]lootTable

// CT0 has up to five decimal places per input. Preserve the exact product,
// including rare drops. An item threshold can exceed 100 in GrandBoss groups.
var decimalChance = regexp.MustCompile(`^[0-9]{1,3}(\.[0-9]{1,5})?$`)

// SetString interprets leading zeros on integers as octal without a decimal point.
func parseThreshold(raw string) *big.Rat {
	if !decimalChance.MatchString(raw) {
		return nil
	}
	if !strings.Contains(raw, ".") {
		raw += ".0"
	}
	n, ok := new(big.Rat).SetString(raw)
	if !ok {
		return nil
	}
	return n
}

func baseChance(group, item string) string {
	p := parseThreshold(item)
	if p == nil {
		return ""
	}
	if group != "" {
		g := parseThreshold(group)
		if g == nil || g.Cmp(big.NewRat(100, 1)) > 0 {
			return ""
		}
		p.Mul(p, g).Quo(p, big.NewRat(100, 1))
	}
	// NpcTemplate.calculateGroupDrop compares one roll in [0,100) with
	// the scaled threshold. Excess does not create another quantity roll.
	if p.Cmp(big.NewRat(100, 1)) >= 0 {
		return "100"
	}
	return percentString(p)
}

func percentString(p *big.Rat) string {
	return strings.TrimSuffix(strings.TrimRight(p.FloatString(12), "0"), ".")
}

// The 0.1.27 ZIP sorts ascending, rolls afresh against the running
// threshold and stops on success at x1. This is selection within one
// group, before level checks and replacement by the NPC-wide limit.
func javaGroupOdds(rows []lootOdds) {
	if len(rows) < 2 {
		return
	}
	group := parseThreshold(rows[0].GroupChance)
	if group == nil {
		return
	}
	type choice struct {
		pos    int
		weight *big.Rat
	}
	order := make([]choice, len(rows))
	for i, r := range rows {
		if r.Base == "" {
			return
		}
		order[i] = choice{i, parseThreshold(r.Item.Chance)}
	}
	slices.SortStableFunc(order, func(a, b choice) int { return a.weight.Cmp(b.weight) })
	sum, reach, hundred := new(big.Rat), big.NewRat(1, 1), big.NewRat(100, 1)
	for _, r := range order {
		sum.Add(sum, r.weight)
		roll := new(big.Rat).Mul(sum, group)
		roll.Quo(roll, hundred)
		if roll.Cmp(hundred) > 0 {
			roll.Set(hundred)
		}
		selected := new(big.Rat).Mul(reach, roll)
		rows[r.pos].Java = percentString(selected)
		reach.Sub(reach, selected.Quo(selected, hundred))
	}
}

func (idx lootIndex) add(source string, file lootFile) error {
	for _, npc := range file.NPCs {
		key := lootKey{source, npc.ID}
		if _, ok := idx[key]; ok {
			return fmt.Errorf("duplicate NPC %s in %s", npc.ID, source)
		}
		table := lootTable{}
		for _, list := range npc.Lists.Tables {
			kind := list.XMLName.Local
			if kind != "drop" && kind != "spoil" {
				continue
			}
			group := 0
			for _, entry := range list.Entries {
				switch entry.XMLName.Local {
				case "item":
					table[kind] = append(table[kind], lootOdds{Item: entry.lootItem, Base: baseChance("", entry.Chance)})
				case "group":
					group++
					start := len(table[kind])
					for _, item := range entry.Items {
						odds := lootOdds{Item: item, Group: group, GroupChance: entry.Chance}
						if entry.Chance != "" {
							odds.Base = baseChance(entry.Chance, item.Chance)
						}
						table[kind] = append(table[kind], odds)
					}
					if kind == "drop" {
						javaGroupOdds(table[kind][start:])
					}
				}
			}
		}
		idx[key] = table
	}
	return nil
}

// Only the standard batches contain drop tables in CT0 0.1.27.
// Select the same representation as the verified pack, never mix XML and JSON.
func loadLoot(root string) (lootIndex, error) {
	if root == "" {
		return nil, nil
	}
	suffix := ""
	if _, err := os.Stat(filepath.Join(root, "definitions.json")); err == nil {
		suffix = ".json"
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	dir := filepath.Join(root, "data", "stats", "npcs")
	files, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) && suffix == "" {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	idx := lootIndex{}
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".xml"+suffix) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil {
			return nil, err
		}
		var file lootFile
		if suffix == "" {
			err = xml.Unmarshal(raw, &file)
		} else {
			err = gamedata.DecodeDefinition(raw, &file)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name(), err)
		}
		if err = idx.add("stats/npcs/"+strings.TrimSuffix(f.Name(), suffix), file); err != nil {
			return nil, err
		}
	}
	return idx, nil
}

// Odds are positional. Only attach them when the entire ordered list matches
// the read-only index, including repeated item IDs with different quantities.
func (idx lootIndex) page(body json.RawMessage) (json.RawMessage, error) {
	var page catalogPage
	if err := json.Unmarshal(body, &page); err != nil {
		return nil, err
	}
	for i := range page.Items {
		row := &page.Items[i]
		table := idx[lootKey{row.Source, row.Code}]
		if len(table) == 0 {
			continue
		}
		var props map[string]json.RawMessage
		if err := json.Unmarshal(row.Props, &props); err != nil {
			return nil, err
		}
		row.Loot = lootTable{}
	methods:
		for kind, odds := range table {
			var items []lootItem
			if json.Unmarshal(props[kind], &items) != nil || len(items) != len(odds) {
				continue
			}
			for j, item := range items {
				if item != odds[j].Item {
					continue methods
				}
			}
			row.Loot[kind] = odds
		}
	}
	return json.Marshal(page)
}
