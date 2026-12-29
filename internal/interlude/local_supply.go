//go:build localdev && botworldtest

package interlude

import (
	"context"
	"database/sql"
	"time"

	"l2solo/internal/storage"
)

// Optional field supply for the isolated hunt. Only the server fixture can
// supply a price. The local roster never includes network players.
type huntSupply struct {
	enabled                  bool
	cursor                   int
	bought, spent, sponsored int64
}

func (w *localWorld) resupply(ctx context.Context) error {
	stock := &w.supply
	if !stock.enabled {
		return nil
	}
	def := w.game.defs[1060]
	if def.price <= 0 || !def.stackable || def.potion == nil {
		return errRefused
	}
	// Stagger inspections over five seconds. Never spend a second party's
	// money or complete more than one purchase for this group per visit.
	start := stock.cursor
	stock.cursor = (start + 1) % 50
	for i := start; i < len(w.parties); i += 50 {
		p := &w.parties[i]
		if p.focus != nil || p.escape != nil {
			continue
		}
		for _, b := range p.roster {
			s := p.members[b.ID]
			if !s.inside || s.health <= 0 || s.count(1060) > 4 || len(s.pending) > 0 {
				continue
			}
			payer := s
			for _, ally := range p.roster {
				a := p.members[ally.ID]
				if a.inside && a.health > 0 && a.count(57) > payer.count(57) && distance3(position(a.selected), position(s.selected)) <= 600 {
					payer = a
				}
			}
			amount := min(20-s.count(1060), payer.count(57)/def.price)
			if amount <= 0 {
				continue
			}
			cost := amount * def.price
			err := pulseTransaction(ctx, w.game, w.writeTimeout, func(_ *sql.Tx, q *storage.Queries, tx context.Context) error {
				if err := payer.spend(tx, q, payer.findItem(57), cost); err != nil {
					return err
				}
				return s.give(tx, q, 1060, amount)
			})
			if err != nil {
				return err
			}
			stock.bought += int64(amount)
			stock.spent += int64(cost)
			// Refresh both bags only after commit. Any read failure stops the
			// owner loop; never retry a purchase with an uncertain result.
			reload, cancel := context.WithTimeout(ctx, 3*time.Second)
			err = s.loadBags(reload)
			if err == nil && payer != s {
				stock.sponsored++
				err = payer.loadBags(reload)
			}
			cancel()
			if err != nil {
				return err
			}
			break
		}
	}
	return nil
}
