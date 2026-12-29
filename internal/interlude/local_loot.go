//go:build localdev && botworldtest

package interlude

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"time"

	"l2solo/internal/storage"
)

// Local sinks consume only their own drops. Network clients still use syncLoot.
func (w *localWorld) indexDrops(now time.Time) {
	ground := &w.game.ground
	ground.Lock()
	defer ground.Unlock()
	for _, s := range w.looters {
		clear(s.seen)
	}
	clear(w.looters)
	w.looters = w.looters[:0]
	for id, v := range ground.items {
		if v.claimed {
			continue
		}
		if now.Sub(v.at) >= v.duration {
			if v.item == 57 {
				w.expiredAdena += int64(v.count)
			}
			delete(ground.items, id)
			continue
		}
		s := w.owners[v.owner]
		if s == nil || !s.inside || s.actor == nil || s.actor.id != v.owner || !nearCell(cellID(v.point), s.cell) {
			continue
		}
		if len(s.seen) == 0 {
			w.looters = append(w.looters, s)
		}
		if s.seen == nil {
			s.seen = make(map[int32]*pile)
		}
		s.seen[id] = v
	}
}

func (p *botParty) collect(now time.Time) (bool, error) {
	busy := false
	for _, b := range p.roster {
		s := p.members[b.ID]
		if s.picking != 0 {
			busy = true
			continue
		}
		if len(s.seen) == 0 || s.health < .25*s.base().hp || len(s.move.path) > 0 {
			continue
		}
		var best *pile
		dist := 220.
		// In solo mode the owner can return for its own drops after a pursuit.
		// The actual pickup still requires the standard route and reach checks.
		if s.writes != nil && s.writes.solo != nil {
			dist = 1250
		}
		for _, v := range s.seen {
			d := distance3(position(s.selected), v.point)
			if d < dist || d == dist && best != nil && v.id < best.id {
				best, dist = v, d
			}
		}
		if best == nil {
			continue
		}
		// Leave a short observation window between a drop and the solo pickup.
		if len(s.pending) > 0 || s.writes.solo != nil && now.Sub(best.at) < 500*time.Millisecond {
			busy = true
			continue
		}
		before := len(s.writes.pickups)
		if err := s.action(packet{4}.ints(best.id, 0, 0, 0).bytes(0), now); err != nil {
			return false, err
		}
		if s.picking != 0 || s.seen[best.id] == nil || len(s.writes.pickups) > before {
			busy = true
		}
	}
	return busy, nil
}

// The owner loop has exclusive access to all these bags. Human participants,
// special items and dirty bags keep the synchronous party path.
func (w *localWorld) queuePartyLoot(s *play, r *partyRoster, v *pile) bool {
	d, ok := w.game.defs[v.item]
	if !ok || v.count <= 0 || v.owner != s.actor.id || r.channelPool || r.cursor == nil {
		return false
	}
	// Special consumables and control items keep their original handlers.
	if d.herb != nil || d.potion != nil || d.arrow || d.lure || d.petSpecies != "" || d.handler != "" || v.item == 57 && !d.stackable {
		return false
	}
	members := make([]*play, len(r.members))
	found := false
	for i, a := range r.members {
		m := w.owners[a.id]
		pos := a.here.Load()
		if m == nil || m.actor != a || pos == nil || a.roster() != r || a.lootDirty.Load() {
			return false
		}
		if distance3(position(s.selected), pos.point) <= 1500 {
			members[i] = m
			found = found || m == s
		}
	}
	if !found {
		return false
	}
	if v.item != 57 {
		s.writes.pickups = append(s.writes.pickups, pendingPickup{s: s, drop: v, roster: r, recipients: members})
		return true
	}
	var group []*lootRecipient
	var picker *lootRecipient
	for _, m := range members {
		if m == nil {
			continue
		}
		rec := &lootRecipient{a: m.actor, items: m.bag()}
		if !rec.fits(57, d) || m.count(57) > math.MaxInt32-v.count {
			return false
		}
		if m == s {
			picker = rec
		}
		group = append(group, rec)
	}
	// Adena never advances the item rotation. Draw the remainder once.
	alloc := partyAllocation(group, picker, r.mode, nil, 57, v.count, d, false, s.pathRoll)
	shares := make(map[*play]int32, len(group))
	for rec, n := range alloc {
		if n > 0 {
			shares[w.owners[rec.a.id]] = n
		}
	}
	s.writes.pickups = append(s.writes.pickups, pendingPickup{s: s, drop: v, roster: r, shares: shares})
	return true
}

func (b *pulseWrites) retireClaims(g *Game, refused map[*pile]bool) {
	ground := &g.ground
	ground.Lock()
	defer ground.Unlock()
	for _, p := range b.pickups {
		if refused[p.drop] {
			p.drop.claimed = false
			continue
		}
		if ground.items[p.drop.id] == p.drop {
			delete(ground.items, p.drop.id)
		}
		delete(p.s.seen, p.drop.id)
	}
	clear(b.pickups)
	b.pickups = b.pickups[:0]
}

func (b *pulseWrites) finishPickups(g *Game, rows *pickupResult) {
	if len(b.pickups) == 0 {
		return
	}
	ground := &g.ground
	ground.Lock()
	for _, p := range b.pickups {
		if rows == nil || rows.refused[p.drop] {
			p.drop.claimed = false
			continue
		}
		if b.solo != nil {
			p.drop.picker = p.s.actor
		}
		delete(ground.items, p.drop.id)
		delete(p.s.seen, p.drop.id)
	}
	ground.Unlock()
	if rows != nil {
		rows.publish(g)
		for s, row := range rows.coins {
			if stack := s.findItem(57); stack != nil {
				stack.InterludeItem = row
			} else {
				s.bags[row.CharacterID] = append(s.bag(), held{row, g.defs[57]})
			}
		}
	}
	clear(b.pickups)
	b.pickups = b.pickups[:0]
}

func (b *pulseWrites) writePickups(ctx context.Context, tx *sql.Tx, q *storage.Queries, g *Game, result *pickupResult) (map[*play]storage.InterludeItem, error) {
	if len(b.pickups) == 0 {
		return nil, nil
	}
	amounts := map[int32]storage.PickInterludeAdenaParams{}
	players := map[int32]*play{}
	seen := map[int32]bool{}
	grouped := false
	for _, p := range b.pickups {
		v := p.drop
		g.ground.Lock()
		valid := g.ground.items[v.id] == v && v.claimed
		g.ground.Unlock()
		if seen[v.id] || !valid || v.owner != p.s.selected.ObjectID || v.count <= 0 {
			return nil, errors.New("invalid local pickup")
		}
		seen[v.id] = true
		if v.item != 57 {
			if p.roster == nil || len(p.recipients) == 0 {
				return nil, errors.New("missing item recipients")
			}
			result.goods = append(result.goods, p)
			continue
		}
		shares := p.shares
		if p.roster == nil {
			shares = map[*play]int32{p.s: v.count}
		} else {
			grouped = true
			// Use membership at pickup, as in shareLoot. A later invitation
			// must neither redirect coins nor abort an unrelated party's batch.
			if !slices.Contains(p.roster.members, p.s.actor) {
				return nil, errors.New("picker outside party snapshot")
			}
		}
		left := v.count
		for s, n := range shares {
			id := s.selected.ObjectID
			entry := amounts[id]
			if n <= 0 || n > left || entry.Amount > math.MaxInt32-n || players[id] != nil && players[id] != s || p.roster != nil && !slices.Contains(p.roster.members, s.actor) {
				return nil, errors.New("invalid local adena allocation")
			}
			left -= n
			entry.ObjectID, entry.OwnerName = id, s.user
			entry.Amount += n
			amounts[id] = entry
			players[id] = s
		}
		if left != 0 {
			return nil, errors.New("incomplete local adena allocation")
		}
	}
	if len(amounts) == 0 {
		return nil, nil
	}
	entries := make([]storage.PickInterludeAdenaParams, 0, len(amounts))
	for _, entry := range amounts {
		entries = append(entries, entry)
	}
	data, err := json.Marshal(entries)
	if err != nil {
		return nil, err
	}
	if grouped {
		// Match shareLoot lock order. Verify capacity in the transaction even
		// when the live bag is stale. No client can take a partial allocation.
		if err = result.lockOwners(ctx, tx, data, len(entries)); err != nil {
			return nil, err
		}
		var full bool
		err = tx.QueryRowContext(ctx, `/* PartyCoinCapacity */ SELECT EXISTS(
 SELECT i.character_id FROM interlude_items i JOIN jsonb_to_recordset($1::jsonb) b(object_id int) ON i.character_id=b.object_id
 GROUP BY i.character_id HAVING count(*)>=100 AND NOT bool_or(i.item_id=57))`, data).Scan(&full)
		if err != nil {
			return nil, err
		}
		if full {
			return nil, errors.New("party inventory capacity changed")
		}
	}
	result.journal.Coins = entries
	rows, err := q.PickInterludeAdenaBatch(ctx, data)
	if err != nil {
		return nil, err
	}
	results := make(map[*play]storage.InterludeItem, len(rows))
	for _, r := range rows {
		s := players[r.CharacterID]
		if s == nil || r.ItemID != 57 || r.EquippedSlot >= 0 {
			return nil, errors.New("unexpected pickup row")
		}
		results[s] = r
	}
	if len(results) != len(amounts) {
		return nil, errors.New("pickup recipient changed")
	}
	return results, nil
}
