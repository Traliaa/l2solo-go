package interlude

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"l2solo/internal/storage"
)

// A spawn slot survives a different random location and reordered runtime
// object IDs. The token belongs to exactly one life of that spawn.
type spoilRecord struct {
	Token, Spawn             string
	Template, Owner, X, Y, Z int32
	Expires                  time.Time
	Loot                     map[int32]int32
}

func (n *npc) spoilSlot() string {
	if n.spawnSlot != "" {
		return n.spawnSlot
	}
	return fmt.Sprintf("object/%d", n.id)
}

func (n *npc) planSpoil(level int32, now time.Time, death *storage.CommitRaidDeathParams) *spoilRecord {
	if n.spoil == nil || n.respawn <= 0 && death == nil {
		return nil
	}
	end := now.Add(n.respawn)
	if death != nil {
		end = time.UnixMilli(death.RespawnMs)
	}
	at := n.location()
	return &spoilRecord{Token: rand.Text(), Spawn: n.spoilSlot(), Template: n.data.ID, Owner: n.spoil.owner, X: at.x, Y: at.y, Z: at.z, Expires: end, Loot: n.spoilRoll(level)}
}

func saveCorpses(ctx context.Context, q *storage.Queries, records []*spoilRecord) error {
	if len(records) == 0 {
		return nil
	}
	raw, err := json.Marshal(records)
	if err != nil {
		return err
	}
	n, err := q.SaveSpoilCorpses(ctx, raw)
	if err == nil && n != int64(len(records)) {
		return errors.New("duplicate spoil life")
	}
	return err
}

func takeSpoil(ctx context.Context, q *storage.Queries, token string) error {
	if token == "" {
		return nil
	}
	n, err := q.TakeSpoil(ctx, token)
	if err != nil {
		return err
	}
	if n != 1 {
		return errRefused
	}
	return nil
}

// Validate the complete set before mutating NPCs or admitting sessions.
func (g *Game) loadCorpses(ctx context.Context) (func(), error) {
	rows, err := g.q.LoadSpoilCorpses(ctx)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return func() {}, nil
	}
	type restored struct {
		record          spoilRecord
		swept, consumed bool
	}
	active := make(map[string]restored, len(rows))
	for _, row := range rows {
		var d spoilRecord
		if err = json.Unmarshal(row.Payload, &d); err != nil {
			return nil, err
		}
		if d.Token == "" || d.Token != row.Token || d.Spawn == "" || d.Owner <= 0 || d.Loot == nil {
			return nil, errors.New("invalid spoil record")
		}
		for id, count := range d.Loot {
			if _, ok := g.defs[id]; !ok || count <= 0 {
				return nil, fmt.Errorf("invalid spoil item %d", id)
			}
		}
		if _, ok := active[d.Spawn]; ok {
			return nil, fmt.Errorf("multiple live corpses for %s", d.Spawn)
		}
		active[d.Spawn] = restored{d, row.Swept, row.Consumed}
	}
	matches := make(map[*npc]restored, len(rows))
	found := make(map[string]bool, len(rows))
	for _, n := range g.mobiles {
		slot := n.spoilSlot()
		if d, ok := active[slot]; ok {
			if found[slot] || d.record.Template != n.data.ID {
				return nil, fmt.Errorf("spoil template mismatch for %s", slot)
			}
			matches[n] = d
			found[slot] = true
		}
	}
	if len(active) != len(found) {
		return nil, errors.New("spoil spawn mismatch, check world pack")
	}
	return func() {
		for n, s := range matches {
			d := s.record
			if n.raid != nil && n.raid.boss != n && n.raid.down.Load() {
				continue
			}
			n.mu.Lock()
			n.hp = 0
			n.revive = d.Expires
			n.moved.Store(&point{d.X, d.Y, d.Z})
			n.battle = battle{corpseToken: d.Token, consumedBody: s.consumed}
			if !s.swept && !s.consumed {
				n.spoil = &spoilClaim{owner: d.Owner, loot: d.Loot}
			}
			n.mu.Unlock()
		}
	}, nil
}
