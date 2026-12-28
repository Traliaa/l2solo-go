package main

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strings"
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

// The flattened list and the odds must agree for every occurrence,
// including repeated IDs. Reject a broken projection before serving it.
func (idx lootIndex) attach(row *catalogRow) error {
	table := idx[lootKey{row.Source, row.Code}]
	if len(table) == 0 {
		return nil
	}
	var props map[string]json.RawMessage
	if err := json.Unmarshal(row.Props, &props); err != nil {
		return err
	}
	for kind, odds := range table {
		var items []lootItem
		if err := json.Unmarshal(props[kind], &items); err != nil {
			return err
		}
		if len(items) != len(odds) {
			return fmt.Errorf("NPC %s %s count mismatch", row.Code, kind)
		}
		for j, item := range items {
			if item != odds[j].Item {
				return fmt.Errorf("NPC %s %s mismatch at %d", row.Code, kind, j)
			}
		}
	}
	row.Loot = table
	return nil
}
