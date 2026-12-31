package interlude

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"l2solo/internal/storage"
)

// Immutable after publication, including while the combat lock is held.
func (r *tombRoom) eligible(a *participant) bool {
	h := a.here.Load()
	return h != nil && slices.Contains(r.members, a.id) && r.zone.includes(h.point)
}

type tombKill struct {
	r     *tombRoom
	next  tombRecord
	relic func(context.Context, *storage.Queries) error
}

func (k *tombKill) write(ctx context.Context, q *storage.Queries, tx *sql.Tx, server int32) error {
	if k.relic != nil {
		if err := k.relic(ctx, q); err != nil {
			return err
		}
	}
	return k.r.save(ctx, tx, server, k.next)
}

// A kill without drops still has a durable witness. Wait for a pending
// UPDATE to finish, then distinguish a rollback from a different visit.
func (r *tombRoom) committed(parent context.Context, g *Game, next tombRecord) (bool, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 3*time.Second)
	defer cancel()
	raw, err := json.Marshal(next)
	if err != nil {
		return false, err
	}
	var rev int
	var same bool
	err = g.db.QueryRowContext(ctx, `SELECT revision,visit=$4::jsonb FROM public.four_sepulchers
 WHERE server_id=$1 AND manager=$2 AND expires_ms=$3 FOR UPDATE`, g.server.ID, r.hall+31921, r.until.UnixMilli(), string(raw)).Scan(&rev, &same)
	if err != nil {
		return false, err
	}
	return r.outcome(rev, same)
}
func (r *tombRoom) outcome(rev int, same bool) (bool, error) {
	if rev == r.rev {
		return false, nil
	}
	if rev == r.rev+1 && same {
		return true, nil
	}
	return false, errors.New("ambiguous tomb revision")
}

func (s *play) awardTomb(n *npc, now time.Time, shares []share, drops []*pile, corpse *spoilRecord) (*relicGrant, error) {
	r := n.tomb
	r.mu.Lock()
	defer r.mu.Unlock()
	next, ok := r.transition(n, now)
	if !ok || !s.inTombWith(n, now) {
		return nil, errRefused
	}
	var grant *relicGrant
	event := &tombKill{r: r, next: next}
	var granted []*participant
	if item, group := sepulcherGoblet(n.data.ID), s.actor.roster(); item != 0 && group != nil {
		from := position(s.selected)
		event.relic = func(ctx context.Context, q *storage.Queries) error {
			var err error
			granted, err = s.grantGoblets(ctx, q, item, group, from, r)
			return err
		}
	} else if relicMob(n.data.ID) && s.game.dwarves.pages[619] != nil {
		grant, event.relic = s.planRelic(n)
	}
	if err := s.commitKill(shares, false, nil, drops, corpse, event); err != nil {
		return nil, err
	}
	for _, a := range granted {
		a.lootDirty.Store(true)
		s.game.mu.Lock()
		s.game.partySend(a, packet{0x98}.ints(0).text("ItemSound.quest_middle").zero(24))
		s.game.mu.Unlock()
	}
	if grant != nil && grant.count > 0 {
		grant.a.lootDirty.Store(true)
	}
	r.state = next
	r.rev++
	s.game.syncTombNPCs(r, now)
	return grant, nil
}
