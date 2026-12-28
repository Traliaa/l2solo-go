//go:build localdev && botworldtest

package interlude

import (
	"context"
	"encoding/json"
	"errors"
	"math"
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
		for _, v := range s.seen {
			d := distance3(position(s.selected), v.point)
			if d < dist || d == dist && best != nil && v.id < best.id {
				best, dist = v, d
			}
		}
		if best == nil {
			continue
		}
		if len(s.pending) > 0 {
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

func (b *pulseWrites) finishPickups(g *Game, rows []storage.InterludeItem) {
	if len(b.pickups) == 0 {
		return
	}
	ground := &g.ground
	ground.Lock()
	defer ground.Unlock()
	for i, q := range b.pickups {
		if rows == nil {
			q.drop.claimed = false
			continue
		}
		delete(ground.items, q.drop.id)
		s, row := q.s, rows[i]
		delete(s.seen, q.drop.id)
		bag := s.bag()
		found := false
		for j := range bag {
			if bag[j].ItemID == 57 {
				bag[j].InterludeItem = row
				found = true
				break
			}
		}
		if !found {
			s.bags[row.CharacterID] = append(bag, held{row, g.defs[57]})
		}
	}
	clear(b.pickups)
	b.pickups = b.pickups[:0]
}

func (b *pulseWrites) writePickups(ctx context.Context, q *storage.Queries) ([]storage.InterludeItem, error) {
	if len(b.pickups) == 0 {
		return nil, nil
	}
	amounts := map[int32]storage.PickInterludeAdenaParams{}
	seen := map[int32]bool{}
	for _, q := range b.pickups {
		id := q.s.selected.ObjectID
		entry := amounts[id]
		v := q.drop
		if seen[v.id] || !v.claimed || v.owner != id || v.count <= 0 || v.item != 57 || entry.Amount > math.MaxInt32-v.count {
			return nil, errors.New("invalid local adena pickup")
		}
		seen[v.id] = true
		entry.ObjectID, entry.OwnerName = id, q.s.user
		entry.Amount += v.count
		amounts[id] = entry
	}
	entries := make([]storage.PickInterludeAdenaParams, 0, len(amounts))
	for _, entry := range amounts {
		entries = append(entries, entry)
	}
	data, err := json.Marshal(entries)
	if err != nil {
		return nil, err
	}
	results := make([]storage.InterludeItem, len(b.pickups))

	rows, e := q.PickInterludeAdenaBatch(ctx, data)
	if e != nil {
		return nil, e
	}
	byOwner := make(map[int32]storage.InterludeItem, len(rows))
	for _, r := range rows {
		byOwner[r.CharacterID] = r
	}
	for i, p := range b.pickups {
		r, ok := byOwner[p.drop.owner]
		if !ok {
			return nil, errors.New("pickup recipient changed")
		}
		results[i] = r
	}
	return results, nil
}
