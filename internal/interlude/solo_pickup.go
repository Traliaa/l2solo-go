package interlude

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"

	"github.com/sqlc-dev/pqtype"
	"l2solo/internal/storage"
)

var errSoloCommit = errors.New("solo pickup commit outcome unknown")

type soloPickup storage.StageSoloPickupParams

func (p soloPickup) write(ctx context.Context, q *storage.Queries) (storage.InterludeItem, error) {
	switch {
	case p.ItemID == 57:
		return q.PickInterludeAdena(ctx, storage.PickInterludeAdenaParams{OwnerName: p.OwnerName, ObjectID: p.CharacterID, Amount: p.Amount})
	case p.StackID != 0:
		return q.AddInterludeStack(ctx, storage.AddInterludeStackParams{OwnerName: p.OwnerName, CharacterID: p.CharacterID, ItemID: p.ItemID, ObjectID: p.StackID, Amount: p.Amount})
	default:
		return q.StoreInterludeLoot(ctx, storage.StoreInterludeLootParams{OwnerName: p.OwnerName, ObjectID: p.CharacterID, TemplateID: p.ItemID, Amount: p.Amount})
	}
}

// Stage separately so that an aborted delivery survives a process exit.
// The token stays fixed across reconnects and is never supplied by a client.
func (g *Game) stageSolo(ctx context.Context, p soloPickup) error {
	// A failed BEGIN or INSERT without a COMMIT cannot have reserved
	// the pile. Remember any earlier ambiguous COMMIT across retries.
	uncertain := false
	_, err := retryWorldOperation(ctx, func(ctx context.Context) (int64, error) {
		tx, e := g.db.BeginTx(ctx, nil)
		if e != nil {
			return 0, e
		}
		defer func() { _ = tx.Rollback() }()
		q := g.q.WithTx(tx)
		n, e := q.StageSoloPickup(ctx, storage.StageSoloPickupParams(p))
		if e != nil {
			return 0, e
		}
		if n == 1 {
			if strings.HasPrefix(p.Token, visiblePrefix) {
				if e = consumeVisible(ctx, q, p.Token, p.ItemID, p.Amount); e != nil {
					return 0, e
				}
			}
			if e = tx.Commit(); e != nil {
				uncertain = true
				return 0, errors.Join(errSoloCommit, e)
			}
			return n, nil
		}
		prior, e := q.SoloPickup(ctx, storage.SoloPickupParams{Token: p.Token, OwnerName: p.OwnerName})
		if e != nil {
			return 0, e
		}
		if prior.CharacterID != p.CharacterID || prior.ItemID != p.ItemID || prior.Amount != p.Amount || prior.StackID != p.StackID {
			return 0, errors.New("solo pickup token mismatch")
		}
		return 1, nil
	})
	if err != nil && uncertain {
		return errors.Join(errSoloCommit, err)
	}
	return err
}

// Once reserved, the ground object must never be offered to another
// recipient. A failed delivery is drained before the next bag load.
func (g *Game) reserveAndDeliver(ctx context.Context, p soloPickup, token string) (storage.InterludeItem, bool, error) {
	p.Token = token
	if token == "" {
		p.Token = rand.Text()
	}
	if err := g.stageSolo(ctx, p); err != nil {
		if !errors.Is(err, errSoloCommit) {
			return storage.InterludeItem{}, false, err
		}
		// A lost response to the intent itself is distinct from a lost COMMIT.
		// At most one active game session owns each account. Keep this one
		// outstanding request until its next login can confirm the insert.
		g.ground.Lock()
		if g.ground.uncertain == nil {
			g.ground.uncertain = make(map[string]soloPickup)
		}
		g.ground.uncertain[p.OwnerName] = p
		g.ground.Unlock()
		slog.Warn("solo pickup reservation unconfirmed", "character", p.CharacterID)
		return storage.InterludeItem{}, true, err
	}
	row, err := g.deliverSolo(ctx, p.OwnerName, p.Token)
	if err != nil {
		slog.Warn("solo pickup awaiting recovery", "character", p.CharacterID)
	}
	return row, true, err
}

func (g *Game) deliverSolo(ctx context.Context, owner, token string) (storage.InterludeItem, error) {
	return retryWorldOperation(ctx, func(ctx context.Context) (storage.InterludeItem, error) {
		var row storage.InterludeItem
		tx, err := g.db.BeginTx(ctx, nil)
		if err != nil {
			return row, err
		}
		defer func() { _ = tx.Rollback() }()
		q := g.q.WithTx(tx)
		plan, err := q.SoloPickup(ctx, storage.SoloPickupParams{Token: token, OwnerName: owner})
		if err != nil {
			return row, err
		}
		p := soloPickup{Token: token, OwnerName: owner, CharacterID: plan.CharacterID, ItemID: plan.ItemID, Amount: plan.Amount, StackID: plan.StackID}
		if plan.Result.Valid {
			if err = json.Unmarshal(plan.Result.RawMessage, &row); err != nil {
				return row, err
			}
			if row.CharacterID != p.CharacterID || row.ItemID != p.ItemID || row.ObjectID <= 0 {
				return row, errors.New("invalid pickup receipt")
			}
			return row, nil
		}
		row, err = p.write(ctx, q)
		if err != nil {
			return row, err
		}
		raw, err := json.Marshal(row)
		if err != nil {
			return row, err
		}
		n, err := q.FinishSoloPickup(ctx, storage.FinishSoloPickupParams{Token: token, Result: pqtype.NullRawMessage{RawMessage: raw, Valid: true}})
		if err != nil || n != 1 {
			return row, errors.Join(err, errors.New("missing solo pickup reservation"))
		}
		if err = tx.Commit(); err != nil {
			return storage.InterludeItem{}, errors.Join(errSoloCommit, err)
		}
		return row, nil
	})
}

func (g *Game) resumeSolo(ctx context.Context, owner string) error {
	g.ground.Lock()
	p, ok := g.ground.uncertain[owner]
	g.ground.Unlock()
	if ok {
		if err := g.stageSolo(ctx, p); err != nil {
			return err
		}
		g.ground.Lock()
		delete(g.ground.uncertain, owner)
		g.ground.Unlock()
	}
	for {
		key, err := g.q.NextSoloPickup(ctx, owner)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return err
		}
		if _, err = g.deliverSolo(ctx, owner, key); err != nil {
			return err
		}
	}
	return nil
}
