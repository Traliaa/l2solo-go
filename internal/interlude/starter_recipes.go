package interlude

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"l2solo/internal/gamedata"
	"l2solo/internal/storage"
)

type craftItem struct {
	ID    int32 `xml:"id,attr"`
	Count int32 `xml:"count,attr"`
}
type craftRecipe struct {
	ID        int32       `xml:"id,attr"`
	Scroll    int32       `xml:"recipeId,attr"`
	Level     int32       `xml:"craftLevel,attr"`
	Kind      string      `xml:"type,attr"`
	Chance    int32       `xml:"successRate,attr"`
	Materials []craftItem `xml:"ingredient"`
	Output    craftItem   `xml:"production"`
	Cost      struct {
		Name string `xml:"name,attr"`
		MP   int32  `xml:"value,attr"`
	} `xml:"statUse"`
}

func (p *gamePack) loadRecipes(root string) error {
	var doc struct {
		Rows []craftRecipe `xml:"item"`
	}
	if p.report.JSONFiles > 0 {
		raw, err := os.ReadFile(filepath.Join(root, "extra/Recipes.xml.json"))
		if err != nil {
			return err
		}
		if err = gamedata.DecodeDefinition(raw, &doc); err != nil {
			return err
		}
	} else if err := readDataXML(filepath.Join(root, "data/Recipes.xml"), &doc); err != nil {
		return err
	}
	p.recipes = map[int32]craftRecipe{}
	p.scrolls = map[int32]int32{}
	for _, r := range doc.Rows {
		if r.Kind != "dwarven" || r.Level != 1 {
			continue
		}
		if r.ID <= 0 || p.recipes[r.ID].ID != 0 || p.scrolls[r.Scroll] != 0 || r.Chance != 100 || len(r.Materials) == 0 || r.Cost.Name != "MP" || r.Cost.MP <= 0 {
			return fmt.Errorf("unsupported dwarf recipe %d", r.ID)
		}
		for _, item := range append(slices.Clone(r.Materials), r.Output, craftItem{r.Scroll, 1}, craftItem{7609, 1}) {
			if item.ID <= 0 || item.Count <= 0 {
				return fmt.Errorf("invalid item in recipe %d", r.ID)
			}
			if _, ok := p.defs[item.ID]; !ok {
				d, err := p.readItem(root, item.ID)
				if err != nil {
					return err
				}
				p.defs[item.ID] = d
			}
		}
		p.recipes[r.ID] = r
		p.scrolls[r.Scroll] = r.ID
	}
	if len(p.recipes) == 0 {
		return errors.New("no starting dwarf recipes")
	}
	return nil
}

func (s *play) craftLimit() int {
	limit := 50
	canCraft := false
	for _, d := range s.learned {
		switch d.ID {
		case 172:
			canCraft = d.DisplayLevel >= 1
		case 1368:
			extra, err := d.scalar("#power")
			if err == nil {
				limit += int(extra)
			}
		}
	}
	if !canCraft || (s.selected.ClassID != 53 && s.selected.ClassID != 54 && s.selected.ClassID != 56) {
		return 0
	}
	return limit
}

func (s *play) recipeRequest(b []byte) error {
	if len(b) != 5 {
		return errPacket
	}
	return s.recipeAction(b[0], int32(le.Uint32(b[1:])), nil)
}

func (s *play) recipeAction(op byte, id int32, scroll *held) error {
	if op == 0xac {
		for _, h := range s.pending {
			if h.spell != nil || h.heal != nil {
				return s.send(packet{37})
			}
		}
	}
	limit := s.craftLimit()
	r, ok := s.game.recipes[id]
	if s.health <= 0 || limit == 0 || len(s.game.recipes) == 0 || op == 0xac && id != 0 || op != 0xac && !ok {
		return s.send(packet{37})
	}
	if op == 0xaf && (s.mp < r.Cost.MP || s.auto != nil || len(s.pending) > 0 || time.Now().Before(s.ready)) {
		return s.send(packet{37})
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	tx, err := s.game.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	char := s.selected.ObjectID
	var locked int32
	err = tx.QueryRowContext(ctx, "SELECT object_id FROM interlude_characters WHERE object_id=$1 AND owner_name=$2 AND class_id IN (53,54,56) FOR UPDATE", char, s.user).Scan(&locked)
	if err != nil {
		return s.exchangeResult(err)
	}
	rows, err := tx.QueryContext(ctx, "SELECT recipe_id FROM interlude_recipes WHERE character_id=$1 ORDER BY recipe_id", char)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	var ids []int32
	for rows.Next() {
		var v int32
		if err = rows.Scan(&v); err != nil {
			return err
		}
		ids = append(ids, v)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	learned := slices.Contains(ids, id)
	q := storage.New(tx)
	switch op {
	case 0x14:
		if learned || len(ids) >= limit || scroll == nil || scroll.ItemID != r.Scroll {
			return s.send(packet{37})
		}
		if err = s.spend(ctx, q, scroll, 1); err == nil {
			_, err = tx.ExecContext(ctx, "INSERT INTO interlude_recipes(character_id,recipe_id) VALUES ($1,$2)", char, id)
		}
		ids = append(ids, id)
	case 0xad:
		if !learned {
			return s.send(packet{37})
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM interlude_recipes WHERE character_id=$1 AND recipe_id=$2", char, id)
		ids = slices.Delete(ids, slices.Index(ids, id), slices.Index(ids, id)+1)
	case 0xae, 0xaf:
		if !learned {
			return s.send(packet{37})
		}
		if op == 0xaf {
			for _, m := range r.Materials {
				if err = s.spend(ctx, q, s.findItem(m.ID), m.Count); err != nil {
					return s.exchangeResult(err)
				}
			}
			err = s.give(ctx, q, r.Output.ID, r.Output.Count)
		}
	case 0xac:
	default:
		return errPacket
	}
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			err = errRefused
		}
		return s.exchangeResult(err)
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if op == 0xaf {
		s.mp -= r.Cost.MP
	}
	if op == 0x14 || op == 0xaf {
		if err = s.loadBags(ctx); err != nil {
			return err
		}
		if err = s.send(s.bag().list(0), s.mana()); err != nil {
			return err
		}
	}
	maxMP := int32(s.base().mp)
	if op == 0xae || op == 0xaf {
		return s.send(packet{0xd7}.ints(id, 0, s.mp, maxMP, 1))
	}
	msg := packet{0xd6}.ints(0, maxMP, int32(len(ids)))
	for i, v := range ids {
		msg = msg.ints(v, int32(i+1))
	}
	return s.send(msg)
}
