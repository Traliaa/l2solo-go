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

func (p *gamePack) ensureTrialRecipes(root string) error {
	// The trial scripts can be installed without the optional starter zones.
	// Keep the general recipe book and private workshops disabled in that mode.
	if p.recipes == nil {
		if err := p.loadRecipeSet(root, true); err != nil {
			return err
		}
	}
	for _, spec := range []struct {
		id, scroll, level int32
		output            craftItem
		materials         []craftItem
	}{
		{314, 3023, 1, craftItem{3030, 1}, []craftItem{{3273, 20}, {3274, 10}, {3275, 10}, {1458, 10}}},
		{315, 3024, 1, craftItem{3139, 1}, []craftItem{{3138, 1}, {3134, 1}, {1458, 10}}},
		{316, 3025, 2, craftItem{3136, 5}, []craftItem{{3137, 1}}},
	} {
		r := p.recipes[spec.id]
		if r.ID != spec.id || r.Kind != "dwarven" || r.Scroll != spec.scroll || p.scrolls[spec.scroll] != spec.id ||
			r.Output != spec.output || r.Chance != 100 || r.Level != spec.level || r.Cost.Name != "MP" || r.Cost.MP != 100 ||
			!slices.Equal(r.Materials, spec.materials) {
			return fmt.Errorf("invalid Warsmith trial recipe %d", spec.id)
		}
	}
	return nil
}

func (p *gamePack) loadRecipes(root string) error {
	return p.loadRecipeSet(root, false)
}

func (p *gamePack) loadRecipeSet(root string, trialsOnly bool) error {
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
	p.trialRecipesOnly = trialsOnly
	p.recipes = map[int32]craftRecipe{}
	p.scrolls = map[int32]int32{}
	for _, r := range doc.Rows {
		if r.Kind != "dwarven" || trialsOnly && (r.ID < 314 || r.ID > 316) {
			continue
		}
		if r.ID <= 0 || p.recipes[r.ID].ID != 0 || r.Level < 1 || r.Level > 9 || r.Chance < 1 || r.Chance > 100 || len(r.Materials) == 0 || r.Cost.Name != "MP" || r.Cost.MP <= 0 {
			return fmt.Errorf("unsupported dwarf recipe %d", r.ID)
		}
		// Living Worlds 0.1.27 repeats Pata at IDs 138 and 436. One
		// physical scroll must register only one copy of this recipe.
		if prev := p.scrolls[r.Scroll]; prev != 0 {
			a := p.recipes[prev]
			if a.Level != r.Level || a.Cost != r.Cost || a.Chance != r.Chance || a.Output != r.Output || !slices.Equal(a.Materials, r.Materials) {
				return fmt.Errorf("conflicting dwarf scroll %d", r.Scroll)
			}
			continue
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
		return errors.New("no dwarf recipes")
	}
	return p.resolveCraftRanks()
}

// Each promoted tree inherits the base passive. Only expose ranks present
// in the loaded character template, with their original SP and level costs.
func (p *gamePack) resolveCraftRanks() error {
	for _, id := range []int32{56, 57, 118} {
		t, ok := p.classes[id]
		if !ok {
			continue
		}
		var def skillDefinition
		for i, v := range t.training {
			if v.ID != 172 {
				continue
			}
			if v.Level == 1 {
				def = v.Def
				continue
			}
			if def.ID != 172 || v.Level > 9 || !v.NPC || v.Auto || v.Cost <= 0 {
				return fmt.Errorf("invalid create item rank %d", v.Level)
			}
			if v.Def.ID == 0 {
				def.DisplayLevel = v.Level
				t.training[i].Def = def
				p.report.FighterTrainable++
			}
		}
	}
	return nil
}

func dwarfCraftLimit(class int32) int32 {
	switch class {
	case 53, 54, 55, 117:
		return 1
	case 56:
		return 4
	case 57, 118:
		return 9
	}
	return 0
}

// Expand Dwarven Craft costs fishing proofs instead of SP. It is
// inherited from Dwarven Fighter and raises the limit by six per rank.
func recipeExpansion(v skillLearn) bool {
	prices := [...]int32{2000, 4000, 6000, 10000, 10000, 10000, 20000, 20000}
	levels := [...]int32{5, 20, 28, 36, 43, 49, 55, 62}
	d := v.Def
	if v.ID != 1368 || v.Level < 1 || int(v.Level) > len(levels) || v.Required != levels[v.Level-1] || v.Cost != 0 || !v.NPC || v.Auto || len(v.Books) != 1 || v.Books[0].ID != fishingProof || v.Books[0].Count != prices[v.Level-1] {
		return false
	}
	if d.ID != 1368 || d.DisplayLevel != v.Level || d.Mode != "P" || d.TargetKind != "SELF" || d.Ranks != "8" || len(d.Effects) != 1 || d.Effects[0].Name != "Buff" || d.Effects[0].Add.Stat != "dwarfRecipeLimit" || d.Effects[0].Add.Value != "#power" {
		return false
	}
	extra, err := d.scalar("#power")
	return err == nil && extra == float64(6*v.Level)
}

func (s *play) craftRank() int32 {
	if s.selected != nil {
		for _, d := range s.learned {
			if d.ID == 172 {
				return min(d.DisplayLevel, dwarfCraftLimit(s.selected.ClassID))
			}
		}
	}
	return 0
}

func (s *play) craftLimit() int {
	limit := 50
	if s.craftRank() < 1 {
		return 0
	}
	for _, d := range s.learned {
		switch d.ID {
		case 1368:
			extra, err := d.scalar("#power")
			if err == nil {
				limit += int(extra)
			}
		}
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
	if !s.ownsCharacter() || limit == 0 || r.Level > s.craftRank() || len(s.game.recipes) == 0 || op == 0xac && id != 0 || op != 0xac && !ok {
		return s.send(packet{37})
	}
	if op == 0xaf && (s.fishingSession != nil || s.mp < r.Cost.MP || s.auto != nil || len(s.pending) > 0 || time.Now().Before(s.ready)) {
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
	err = tx.QueryRowContext(ctx, "SELECT object_id FROM interlude_characters WHERE object_id=$1 AND owner_name=$2 AND class_id=$3 FOR UPDATE", char, s.user, s.selected.ClassID).Scan(&locked)
	if errors.Is(err, sql.ErrNoRows) {
		return s.send(packet{37})
	}
	if err != nil {
		return err
	}
	if op != 0xac && op != 0xad {
		var trained bool
		if err = tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM interlude_training WHERE character_id=$1 AND skill_id=172 AND skill_level >= $2)", char, r.Level).Scan(&trained); err != nil {
			return err
		}
		if !trained {
			return s.send(packet{37})
		}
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
	success := int32(1)
	learned := slices.Contains(ids, id)
	q := storage.New(tx)
	switch op {
	case 0x14:
		if !r.canRegister(ids, limit, scroll) {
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
			if err = s.payRecipe(ctx, q, r); err != nil {
				return s.exchangeResult(err)
			}
			if r.Chance == 100 || s.pathRoll(100) < int(r.Chance) {
				err = s.give(ctx, q, r.Output.ID, r.Output.Count)
			} else {
				success = 0
			}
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
	s.recipeCommitted(op, r, ids)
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
		return s.send(packet{0xd7}.ints(id, 0, s.mp, maxMP, success))
	}
	msg := packet{0xd6}.ints(0, maxMP, int32(len(ids)))
	for i, v := range ids {
		msg = msg.ints(v, int32(i+1))
	}
	return s.send(msg)
}

// Publish session state only after the inventory transaction commits.
func (s *play) recipeCommitted(op byte, r craftRecipe, ids []int32) {
	if s.worldBot {
		s.botBook = append([]int32{}, ids...)
	}
	if op == 0xaf {
		s.mp -= r.Cost.MP
	}
}

func (r craftRecipe) canRegister(ids []int32, limit int, scroll *held) bool {
	return !slices.Contains(ids, r.ID) && len(ids) < limit && scroll != nil && scroll.ItemID == r.Scroll && scroll.Quantity > 0 && scroll.EquippedSlot < 0
}

type recipeDebit struct {
	item   *held
	amount int32
}

// Consume each object at most once. SpendStack and RemoveStack check the
// original quantity, so stale inventory rolls back the entire attempt.
func (s *play) payRecipe(ctx context.Context, q *storage.Queries, r craftRecipe) error {
	debits, err := s.recipeDebits(r)
	if err != nil {
		return err
	}
	for _, d := range debits {
		if err := s.spend(ctx, q, d.item, d.amount); err != nil {
			return err
		}
	}
	return nil
}

// Validate every material and the resulting load before issuing any debit.
func (s *play) recipeDebits(r craftRecipe) ([]recipeDebit, error) {
	items := s.bag()
	debits := make([]recipeDebit, 0, len(r.Materials))
	need := map[int32]int64{}
	for _, m := range r.Materials {
		need[m.ID] += int64(m.Count)
	}
	slots := len(items)
	var weight int64
	for i := range items {
		v := &items[i]
		left := int64(v.Quantity)
		if v.EquippedSlot < 0 && need[v.ItemID] > 0 {
			take := min(left, need[v.ItemID])
			debits = append(debits, recipeDebit{v, int32(take)})
			need[v.ItemID] -= take
			left -= take
			if left == 0 {
				slots--
			}
		}
		weight += left * int64(v.def.weight)
	}
	for _, n := range need {
		if n != 0 {
			return nil, errRefused
		}
	}
	d := s.game.defs[r.Output.ID]
	if !d.stackable || s.receivingStack(r.Output.ID) == nil {
		slots++
	}
	limit := 80
	if dwarfCraftLimit(s.selected.ClassID) > 0 {
		limit = 100
	}
	if slots > limit || weight+int64(d.weight)*int64(r.Output.Count) > int64(s.base().maxLoad) {
		return nil, errRefused
	}
	return debits, nil
}
