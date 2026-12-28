package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"l2solo/internal/gamedata"
)

// Built once, before the socket opens. Rows and their properties are immutable.
type worldCatalog struct {
	mediaDir string
	rows     map[string][]catalogRow
	meta     map[string]int
	items    *gamedata.Catalog
	loot     lootIndex
	classes  map[string]string
	xp       [79]int64
}

var sections = map[string]string{
	"stats/items": "items", "stats/npcs": "npcs", "stats/skills": "skills",
	"Recipes.xml": "recipes", "spawns": "spawns", "teleporters": "teleports",
	"stats/players/templates": "classes", "stats/players/skillTrees": "training",
	"buylists": "shops", "multisell": "exchange", "zones": "zones", "mapregion": "regions",
	"stats/players/experience.xml": "experience", "Doors.xml": "doors",
}

func loadWorldCatalog(ctx context.Context, root, itemsPath string) (*worldCatalog, error) {
	if root == "" {
		return nil, errors.New("CT0_DATAPACK required")
	}
	if itemsPath == "" {
		itemsPath = filepath.Join(root, "items.json")
	}
	items, err := gamedata.Load(itemsPath)
	if err != nil {
		return nil, err
	}
	c := &worldCatalog{
		mediaDir: filepath.Join(root, "media"), items: items,
		rows: map[string][]catalogRow{}, meta: map[string]int{},
		classes: map[string]string{}, loot: lootIndex{},
	}
	count, err := gamedata.WalkDefinitions(root, func(file string, b []byte) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return c.addFile(file, b)
	})
	if err != nil {
		return nil, err
	}
	if count == 0 {
		return nil, errors.New("observer requires definitions.json")
	}
	for _, kind := range sections {
		if len(c.rows[kind]) == 0 {
			return nil, fmt.Errorf("missing section %s", kind)
		}
	}
	for kind, rows := range c.rows {
		c.meta[kind] = len(rows)
		slices.SortFunc(rows, func(a, b catalogRow) int {
			// Unnamed skills were NULLS LAST in the original API.
			if (a.Name == "") != (b.Name == "") {
				return strings.Compare(b.Name, a.Name)
			}
			return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.Code, b.Code), strings.Compare(a.Source, b.Source), cmp.Compare(a.Seq, b.Seq))
		})
	}
	return c, nil
}

func (c *worldCatalog) addFile(file string, b []byte) error {
	kind := "other"
	for prefix, section := range sections {
		if file == prefix || strings.HasPrefix(file, prefix+"/") {
			kind = section
			break
		}
	}
	if kind == "npcs" && path.Dir(file) == "stats/npcs" {
		var batch lootFile
		if err := gamedata.DecodeDefinition(b, &batch); err != nil {
			return err
		}
		if err := c.loot.add(file, batch); err != nil {
			return err
		}
	}
	var root gamedata.Element
	if err := json.Unmarshal(b, &root); err != nil {
		return err
	}
	stripComments(&root)
	nodes := root.Children
	switch kind {
	case "classes":
		nodes = []gamedata.Element{root}
	case "spawns":
		nodes = descendants(root, "npc", nil)
	case "teleports":
		nodes = descendants(root, "location", nil)
	case "training":
		nodes = descendants(root, "skill", nil)
	}
	for i, node := range nodes {
		if err := c.addRow(file, kind, i+1, node); err != nil {
			return err
		}
	}
	return nil
}

// Match the game's text when comments interrupt a value.
func stripComments(e *gamedata.Element) {
	keep := e.Children[:0]
	for _, child := range e.Children {
		if child.Comment {
			if len(keep) == 0 {
				e.Text += child.Tail
			} else {
				keep[len(keep)-1].Tail += child.Tail
			}
			continue
		}
		stripComments(&child)
		keep = append(keep, child)
	}
	e.Children = keep
}

func descendants(e gamedata.Element, tag string, out []gamedata.Element) []gamedata.Element {
	if e.Tag == tag {
		out = append(out, e)
	}
	for _, child := range e.Children {
		out = descendants(child, tag, out)
	}
	return out
}

func properties(e gamedata.Element, npc bool) map[string]any {
	props := map[string]any{}
	for k, v := range e.Attrs {
		props[k] = v
	}
	for _, child := range e.Children {
		key := child.Tag
		name, isSet := child.Attrs["name"]
		switch {
		case key == "set" && isSet:
			props[name] = child.Attrs["val"]
		case len(child.Children) == 0 && strings.TrimSpace(child.Text) != "":
			props[key] = strings.TrimSpace(child.Text)
		case len(child.Attrs) > 0:
			rows, ok := props[key].([]map[string]string)
			if ok || props[key] == nil {
				props[key] = append(rows, child.Attrs)
			}
		}
	}
	if npc {
		for _, key := range []string{"drop", "spoil"} {
			rows := []map[string]string{}
			for _, table := range descendants(e, key, nil) {
				for _, item := range descendants(table, "item", nil) {
					rows = append(rows, item.Attrs)
				}
			}
			props[key] = rows
		}
	}
	return props
}

func (c *worldCatalog) addRow(file, kind string, seq int, e gamedata.Element) error {
	a := e.Attrs
	props := properties(e, kind == "npcs")
	// Only the first direct classId child identifies the record. Some
	// definitions list several classes or also have an unrelated attribute.
	var class string
	for _, child := range e.Children {
		if child.Tag == "classId" {
			class = child.Text
			break
		}
	}
	row := catalogRow{Source: file, Seq: seq, Code: cmp.Or(a["id"], a["skillId"], class, a["level"]),
		Name: cmp.Or(a["name"], a["skillName"], a["town"], strings.TrimSuffix(path.Base(file), ".xml")),
		Tag:  cmp.Or(a["type"], a["kind"], e.Tag)}
	switch kind {
	case "classes":
		c.classes[row.Code] = row.Name
	case "experience":
		level, err := strconv.Atoi(row.Code)
		if err != nil {
			return err
		}
		if level > 0 && level < len(c.xp) {
			xp, err := strconv.ParseInt(a["tolevel"], 10, 64)
			if err != nil {
				return err
			}
			c.xp[level] = xp
		}
	case "npcs":
		if row.Tag == "RaidBoss" || row.Tag == "GrandBoss" {
			kind = "raids"
		}
	case "skills":
		row.Name, _ = props["name"].(string)
		if row.Name == "" {
			switch row.Code {
			case "4217":
				row.Name = "Zaken’s Mass Teleport"
			case "4235":
				row.Name = "Gustav’s Recall"
			}
		}
		id, err := strconv.Atoi(row.Code)
		if err != nil {
			return err
		}
		row.Role = skillRole(id)
		row.category = row.Role
	case "items":
		if !strings.HasPrefix(file, "stats/items/custom/") {
			id, err := strconv.ParseInt(row.Code, 10, 32)
			if err != nil {
				return err
			}
			item, ok := c.items.Lookup(int32(id))
			if !ok {
				return fmt.Errorf("unknown item %s", row.Code)
			}
			row.Name, row.Tag = item.Name, item.Type
			props = item.Props()
			row.Stats = item.StatsMap()
		}
		row.category = itemCategory(row.Tag, props)
		row.grade, _ = props["crystal_type"].(string)
		if row.grade == "" {
			row.grade = "NG"
		}
	}
	raw, err := json.Marshal(props)
	if err != nil {
		return err
	}
	row.Props = raw
	if kind == "npcs" || kind == "raids" {
		if err := c.loot.attach(&row); err != nil {
			return err
		}
	}
	row.search = strings.ToLower(row.Name + "\x00" + row.Tag)
	c.rows[kind] = append(c.rows[kind], row)
	return nil
}
