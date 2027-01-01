package interlude

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"time"

	"l2solo/internal/storage"
)

const visiblePrefix = "ground:"

type visibleDrop struct {
	Token                              string
	Item, Count, Owner, X, Y, Z, Stack int32
	Raid                               bool
	At, Expires                        time.Time
}

func newDropToken() string { return visiblePrefix + rand.Text() }

func (v *pile) snapshot() visibleDrop {
	return visibleDrop{v.token, v.item, v.count, v.owner, v.x, v.y, v.z, v.stack, v.raidDrop, v.at, v.at.Add(v.duration)}
}

func saveKillDrops(ctx context.Context, q *storage.Queries, drops []*pile) error {
	if len(drops) == 0 {
		return nil
	}
	rows := make([]visibleDrop, len(drops))
	for i, v := range drops {
		rows[i] = v.snapshot()
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	n, err := q.SaveVisibleLoot(ctx, raw)
	if err == nil && n != int64(len(rows)) {
		return errors.New("duplicate kill drop token")
	}
	return err
}

// A session may only advertise a persistent item after PostgreSQL has
// acknowledged its snapshot. Never wait for I/O under the ground mutex.
func (s *play) saveVisible(now time.Time) error {
	g := &s.game.ground
	var rows []visibleDrop
	var pending []*pile
	g.Lock()
	for _, v := range g.items {
		if v.saved || v.saving || v.claimed || now.Sub(v.at) >= v.duration || !nearCell(cellID(v.point), s.cell) || s.game.defs[v.item].herb != nil {
			continue
		}
		if v.token == "" {
			v.token = newDropToken()
		}
		v.saving = true
		pending = append(pending, v)
		rows = append(rows, v.snapshot())
	}
	g.Unlock()
	if len(rows) == 0 {
		return nil
	}
	raw, err := json.Marshal(rows)
	if err == nil {
		ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
		defer cancel()
		_, err = retryWorldOperation(ctx, func(ctx context.Context) (int64, error) { return s.game.q.SaveVisibleLoot(ctx, raw) })
	}
	g.Lock()
	for _, v := range pending {
		v.saving = false
		v.saved = err == nil
	}
	g.Unlock()
	return err
}

// Called before accepting sessions. Protocol object IDs are process-local.
// Never reuse the source NPC ID or restart the protection/expiry clock.
func (g *Game) restoreVisible(ctx context.Context) error {
	ground := &g.ground
	ground.Lock()
	restored := ground.restored
	ground.Unlock()
	if restored {
		return nil
	}
	rows, err := g.q.LoadVisibleLoot(ctx)
	if err != nil {
		return err
	}
	drops := make([]*pile, 0, len(rows))
	for _, raw := range rows {
		var d visibleDrop
		if err = json.Unmarshal(raw, &d); err != nil {
			return err
		}
		if d.Token == "" || d.Count <= 0 || d.Item <= 0 || !d.Expires.After(d.At) {
			return errors.New("invalid visible loot")
		}
		drops = append(drops, &pile{point: point{d.X, d.Y, d.Z}, token: d.Token, saved: true, recovered: true, item: d.Item, count: d.Count, owner: d.Owner, stack: d.Stack, raidDrop: d.Raid, at: d.At, duration: d.Expires.Sub(d.At)})
	}
	apply, err := g.loadCorpses(ctx)
	if err != nil {
		return err
	}
	ground.Lock()
	defer ground.Unlock()
	if ground.restored {
		return nil
	}
	apply()
	ground.publishLocked(drops)
	ground.restored = true
	return nil
}

func consumeVisible(ctx context.Context, q *storage.Queries, token string, item, count int32) error {
	n, err := q.ConsumeVisibleLoot(ctx, storage.ConsumeVisibleLootParams{Token: token, ItemID: item, Amount: count})
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("missing visible loot")
	}
	return nil
}

var errKillUnknown = errors.New("kill commit unresolved")

// A plain SELECT may miss an in-flight COMMIT. Probe the unique token
// with an insert that always rolls back. The unpublished ground object
// cannot be picked up while the server is resolving the lethal hit.
func (g *Game) killCommitted(parent context.Context, drops []*pile, corpse *spoilRecord) (bool, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 3*time.Second)
	defer cancel()
	var probe any = []*spoilRecord{corpse}
	if len(drops) > 0 {
		probe = []visibleDrop{drops[0].snapshot()}
	}
	raw, err := json.Marshal(probe)
	if err != nil {
		return false, err
	}
	return retryWorldOperation(ctx, func(ctx context.Context) (bool, error) {
		tx, e := g.db.BeginTx(ctx, nil)
		if e != nil {
			return false, e
		}
		defer func() { _ = tx.Rollback() }()
		var n int64
		if len(drops) > 0 {
			n, e = g.q.WithTx(tx).SaveVisibleLoot(ctx, raw)
		} else {
			n, e = g.q.WithTx(tx).SaveSpoilCorpses(ctx, raw)
		}
		return n == 0, e
	})
}
