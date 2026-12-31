package interlude

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"l2solo/internal/storage"
)

type recipeDepot struct {
	turn  int
	next  time.Time
	retry map[int32]time.Time
}

func (s *play) depotScroll(h held) (craftRecipe, bool) {
	id := s.game.scrolls[h.ItemID]
	r, ok := s.game.recipes[id]
	return r, ok && id > 0 && r.ID == id && r.Scroll == h.ItemID && h.ItemID != 57 && r.Kind == "dwarven" &&
		r.Level >= 1 && r.Level <= 9 && r.Output.ID > 0 && r.Output.Count > 0 && h.CharacterID == s.actor.id &&
		h.EnchantLevel == 0 && s.warehouseAllowed(h, false)
}

func (s *play) depotFree() int {
	return warehouseCapacity(false, true, s.base().race == 4) - len(s.bag())
}

func (w *worldTrio) depotReady(p *huntingParty, s *play, now time.Time) bool {
	if w.qa || w.g.server.ID != 1 || os.Getenv("L2SOLO_BARTZ_RECIPE_DEPOT") != "1" || w.g.trialRecipesOnly ||
		w.peerTrade.pending != nil || p == nil || p.resting || p.waitingParty || p.raid.plan != nil || p.raid.travel != nil ||
		p.raid.mass != nil || p.raid.coalition != nil || p.raid.regroup != nil || w.giranTravelBusy(p) ||
		s == nil || s.game != w.g || s.actor == nil || s.selected == nil || s.craftRank() < 1 || s.depotFree() >= 3 ||
		!s.bartzClanFree(now) || bartzProtected(s) || s.qaPair.restore.ObjectID != 0 || !giranSolo(p, s, now) ||
		s.enchantObject != 0 || s.warehouse != nil || now.Before(s.woundedUntil) {
		return false
	}
	// Start only with 2500 free. Five CT0 fees leave at least 2350 above
	// both living and supplies reserves, including RecipeDepot's 1000 floor.
	if min(s.kitBudget(), s.count(57)-bartzFundReserve(s.base().level)) < 2500 {
		return false
	}
	s.game.mu.Lock()
	defer s.game.mu.Unlock()
	return s.actor.deal == nil && s.actor.cc == nil
}

func (s *play) depotNear(n *npc) bool {
	if n == nil || n.destroyed.Load() || n.data == nil || n.data.Type != "Warehouse" || n.monster() ||
		n.id <= 0 || s.visible[n.id] != n || distance3(position(s.selected), n.location()) > 140 ||
		!s.game.geo.huntSight(position(s.selected), n.location()) {
		return false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.revive.IsZero() && (n.maxHP == 0 || n.hp > 0)
}

func (w *worldTrio) recipeDepotPulse(now time.Time) (bool, error) {
	d := &w.peerTrade.depot
	if w.qa || w.g.server.ID != 1 || os.Getenv("L2SOLO_BARTZ_RECIPE_DEPOT") != "1" || now.Before(d.next) ||
		w.g.db == nil || w.g.q == nil || w.g.kits == nil || len(w.g.scrolls) == 0 {
		return false, nil
	}
	d.next = now.Add(time.Second)
	for range min(64, len(w.parties)) {
		p := w.parties[d.turn%len(w.parties)]
		d.turn = (d.turn + 1) % len(w.parties)
		if p == nil || len(p.members) != 1 {
			continue
		}
		s := p.members[0]
		if !w.depotReady(p, s, now) || now.Before(d.retry[s.actor.id]) {
			continue
		}
		n := s.bartzFundKeeper()
		if !s.depotNear(n) || !slices.ContainsFunc(s.bag(), func(h held) bool { _, ok := s.depotScroll(h); return ok }) {
			continue
		}
		if d.retry == nil {
			d.retry = make(map[int32]time.Time)
		}
		d.retry[s.actor.id] = now.Add(48 * time.Second)
		ok, err := s.bartzWarehouseMenu(n, "DepositP", now)
		if err != nil || !ok {
			return true, err
		}
		ready := func() bool {
			if !w.depotReady(p, s, now) || !s.depotNear(n) || s.pageSource != n || !hasBypass(s.page, fmt.Sprintf("npc_%d_DepositP", n.id)) {
				return false
			}
			_, err := s.warehouseAccess(n, false, false)
			return err == nil
		}
		err = s.depositRecipes(ready)
		if errors.Is(err, errRefused) || errors.Is(err, sql.ErrNoRows) || errors.Is(err, errWarehouseFull) || errors.Is(err, errWarehouseFee) {
			return true, nil
		}
		if err == nil {
			d.retry[s.actor.id] = now.Add(90 * time.Second)
			s.publishPeer()
		}
		return true, err
	}
	return false, nil
}

// RecipeDepot.rank. The ordinary warehouse planner decides whether another
// complete stack fits, including merges into an otherwise full warehouse.
func (s *play) depotPlan(stored bag, book map[int32]bool) (bag, bag, error) {
	type option struct {
		rank int32
		move warehouseMove
	}
	var options []option
	rank, limit := s.craftRank(), s.craftLimit()
	if rank < 1 || s.depotFree() >= 3 {
		return nil, nil, errRefused
	}
	for _, h := range s.bag() {
		r, ok := s.depotScroll(h)
		if !ok {
			continue
		}
		score := 50 - r.Level
		if book[r.ID] {
			score += 50
		} else if len(book) < limit && rank >= r.Level {
			continue
		}
		options = append(options, option{score, warehouseMove{h.ObjectID, h.Quantity}})
	}
	slices.SortStableFunc(options, func(a, b option) int { return int(b.rank - a.rank) })
	var from, to bag
	var moves []warehouseMove
	base := s.base()
	for _, o := range options {
		trial := append(moves, o.move)
		a, b, err := s.warehousePlan(false, false, s.actor.id, trial, s.bag(), s.bag(), stored, warehouseCapacity(false, false, base.race == 4), base.maxLoad)
		if errors.Is(err, errWarehouseFull) {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		from, to, moves = a, b, trial
		if len(moves) >= min(5, 6-s.depotFree()) {
			break
		}
	}
	if len(moves) == 0 {
		return nil, nil, errRefused
	}
	return from, to, nil
}

// Read the current book under the same character lock as recipe registration.
// The bot workshop's cached book can be absent or stale.
func (s *play) depotBook(ctx context.Context, tx *sql.Tx, owner int32) (map[int32]bool, error) {
	var rank, extra int32
	err := tx.QueryRowContext(ctx, `SELECT COALESCE(max(skill_level) FILTER(WHERE skill_id=172),0),
 COALESCE(max(skill_level) FILTER(WHERE skill_id=1368),0) FROM interlude_training WHERE character_id=$1`, owner).Scan(&rank, &extra)
	if err != nil {
		return nil, err
	}
	var expansion int32
	for _, d := range s.learned {
		if d.ID == 1368 {
			expansion = d.DisplayLevel
		}
	}
	if min(rank, dwarfCraftLimit(s.selected.ClassID)) != s.craftRank() || extra != expansion ||
		extra > 8 || s.craftLimit() != 50+6*int(extra) {
		return nil, errRefused
	}
	rows, err := tx.QueryContext(ctx, "SELECT recipe_id FROM interlude_recipes WHERE character_id=$1", owner)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	book := make(map[int32]bool)
	for rows.Next() {
		var id int32
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		if s.game.recipes[id].Kind != "dwarven" {
			return nil, errRefused
		}
		book[id] = true
	}
	return book, rows.Err()
}

// Keep the player warehouseReady gate intact. No client-supplied moves or
// clan destinations can enter this bot-only transaction.
func (s *play) depositRecipes(ready func() bool) error {
	if !ready() {
		return errRefused
	}
	return s.exchangeTx(func(ctx context.Context, q *storage.Queries, tx *sql.Tx) error {
		owner, err := s.warehouseOwner(ctx, tx, false, false)
		if err != nil {
			return err
		}
		if err := s.lockGoods(ctx, q); err != nil {
			return err
		}
		stored, err := s.warehouseStored(ctx, tx, false, owner)
		if err != nil {
			return err
		}
		book, err := s.depotBook(ctx, tx, owner)
		if err != nil {
			return err
		}
		from, to, err := s.depotPlan(stored, book)
		if err != nil {
			return err
		}
		source := s.bag()
		for i, h := range from {
			if h.Quantity == source[i].Quantity {
				continue
			}
			linked, err := q.MarketPetControl(ctx, h.ObjectID)
			if err != nil {
				return err
			}
			if linked {
				return errRefused
			}
		}
		if !ready() {
			return errRefused
		}
		if err := (warehouseSide{owner: owner}).write(ctx, tx, q, source, from); err != nil {
			return err
		}
		return (warehouseSide{owner: owner, stored: true}).write(ctx, tx, q, stored, to)
	})
}
