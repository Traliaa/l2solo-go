package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"strings"
	"time"
)

func itemCategory(tag string, props map[string]any) string {
	switch tag {
	case "Weapon":
		return "weapons"
	case "Armor":
		switch props["bodypart"] {
		case "rfinger;lfinger", "rear;lear", "neck":
			return "jewelry"
		}
		return "armor"
	}
	if props["etcitem_type"] == "RECIPE" {
		return "recipes"
	}
	if props["is_questitem"] == "true" {
		return "quest"
	}
	switch props["etcitem_type"] {
	case "MATERIAL":
		return "materials"
	case "POTION", "ELIXIR", "SCROLL", "ARROW", "SCRL_ENCHANT_WP", "SCRL_ENCHANT_AM", "BLESS_SCRL_ENCHANT_WP", "BLESS_SCRL_ENCHANT_AM":
		return "consumables"
	}
	switch props["handler"] {
	case "SoulShots", "SpiritShot", "BlessedSpiritShot", "FishShots", "BeastSoulShot", "BeastSpiritShot", "PetFood":
		return "consumables"
	}
	return "other"
}

// CT0 0.1.27 primary catalog role. Specific triggers and pet templates
// override the broader ID ranges.
func skillRole(id int) string {
	switch id {
	case 392, 393, 394, 397, 398, 399, 1377, 1378, 1379, 2100, 4468, 4469, 4471, 4472, 4474, 4475, 4477, 4484, 4485, 4489, 4490, 4492, 4493:
		return "service"
	case 4025, 4068, 4079, 4121, 4137, 4138, 4139, 4140, 4230, 4233, 4259, 4260, 4261, 4289, 4378, 5038, 5110, 5111:
		return "pet"
	case 5104, 5105, 5134, 5145:
		return "effect"
	case 165, 332, 333, 444, 1373, 1404:
		return "unconfirmed"
	case 2099, 5144:
		return "player"
	case 10000, 10001:
		return "item"
	}
	switch {
	case id >= 7000 && id <= 7099:
		return "service"
	case id >= 4699 && id <= 4718 || id >= 5135 && id <= 5142 || id >= 5186 && id <= 5201:
		return "pet"
	case id >= 5123 && id <= 5129:
		return "effect"
	case id >= 1316 && id <= 1319 || id >= 5130 && id <= 5133:
		return "unconfirmed"
	case id >= 2000 && id <= 3999 || id >= 5146 && id <= 5177:
		return "item"
	case id >= 4000 && id <= 5299:
		return "npc"
	}
	return "player"
}

func (c *worldCatalog) page(kind, q, category, grade string, offset int, exclude map[string]bool) catalogPage {
	result := catalogPage{Items: []catalogRow{}}
	term := strings.ToLower(q)
	filterCategory := category != "" && category != "all" && category != "groups"
	// Exact IDs precede name and tag matches. Only copy the requested page.
	for _, exact := range []bool{true, false} {
		if exact && q == "" {
			continue
		}
		for i := range c.rows[kind] {
			row := &c.rows[kind][i]
			if (q != "" && row.Code == q) != exact || (!exact && term != "" && !strings.Contains(row.search, term)) {
				continue
			}
			if exclude != nil && (exclude[row.Code] || strings.HasPrefix(row.Source, "stats/items/custom/")) {
				continue
			}
			if grade != "" && grade != row.grade {
				continue
			}
			if category == "" && kind == "skills" && (row.Role == "service" || row.Role == "unconfirmed") {
				continue
			}
			if filterCategory && row.category != category {
				continue
			}
			result.Total++
			if category == "groups" {
				if result.Groups == nil {
					result.Groups = map[string]map[string]int{}
				}
				if result.Groups[row.category] == nil {
					result.Groups[row.category] = map[string]int{}
				}
				result.Groups[row.category][row.grade]++
			} else if result.Total > offset && len(result.Items) < 30 {
				result.Items = append(result.Items, *row)
			}
		}
	}
	return result
}

const heroesSQL = `SELECT name,xp,sp,skills,equipped,class_id::text FROM world_observer.heroes
 WHERE strpos(lower(name),lower($1))>0 ORDER BY xp DESC,name LIMIT 100`

// openWorld fixes search_path to exactly one schema, without a public fallback.
const workerHeroesSQL = `SELECT name,xp,sp,
 (SELECT count(*) FROM interlude_training WHERE character_id=c.object_id),
 (SELECT count(*) FROM interlude_items WHERE character_id=c.object_id AND equipped_slot>=0),
 class_id::text FROM interlude_characters c
 WHERE strpos(lower(name),lower($1))>0 ORDER BY xp DESC,name LIMIT 100`

type heroRow struct {
	Name       string `json:"name"`
	XP         int64  `json:"xp"`
	SP         int    `json:"sp"`
	Skills     int    `json:"skills"`
	Equipped   int    `json:"equipped"`
	Profession string `json:"profession"`
	Level      int    `json:"level"`
}

func queryHeroes(ctx context.Context, db *sql.DB, stmt, q string) ([]heroRow, error) {
	if db == nil {
		return nil, errors.New("world state unavailable")
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	rows, err := db.QueryContext(ctx, stmt, q)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	heroes := []heroRow{}
	for rows.Next() {
		var h heroRow

		if err := rows.Scan(&h.Name, &h.XP, &h.SP, &h.Skills, &h.Equipped, &h.Profession); err != nil {
			return nil, err
		}
		heroes = append(heroes, h)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return heroes, nil
}

func (c *worldCatalog) formatHeroes(heroes []heroRow) (json.RawMessage, error) {
	for i := range heroes {
		h := &heroes[i]
		class := h.Profession
		h.Profession = c.classes[class]
		if h.Profession == "" {
			h.Profession = class
		}
		h.Level = 1
		for h.Level+1 < len(c.xp) && c.xp[h.Level+1] <= h.XP {
			h.Level++
		}
	}
	return json.Marshal(heroes)
}
