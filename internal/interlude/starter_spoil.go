package interlude

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"math"
	"math/rand/v2"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"l2solo/internal/storage"
)

// One spoil claim per life, reset with battle on respawn. Resolve the
// ungrouped x1 loot at death, never reroll on a failed inventory transaction.
type spoilClaim struct {
	owner int32
	loot  map[int32]int32
	busy  bool
}

func (n *npc) rollSpoil(level int32, draw func() float64, amount func(int32) int32) {
	if n.spoil == nil {
		return
	}
	n.spoil.loot = n.rollSpoilItems(level, draw, amount)
}
func (n *npc) spoilRoll(level int32) map[int32]int32 {
	return n.rollSpoilItems(level, rand.Float64, rand.Int32N)
}
func (n *npc) rollSpoilItems(level int32, draw func() float64, amount func(int32) int32) map[int32]int32 {
	drops := npcData{Level: n.data.Level, Groups: []dropGroup{{Chance: 100, Items: n.data.Spoil}}}
	loot := map[int32]int32{}
	for _, v := range drops.roll(level, draw) {
		loot[v.ID] += v.Min + amount(v.Max-v.Min+1)
	}
	return loot
}

// ConditionPlayerCanSweep. Caller holds n.mu. A claim belongs to one
// corpse only, even when the spawn object is reused during a cast.
func (s *play) canSweepLocked(n *npc, now time.Time, r *partyRoster) bool {
	claim := n.spoil
	return n.hp == 0 && !n.resolving && !n.consumedBody && claim != nil && !claim.busy &&
		(claim.owner == s.selected.ObjectID || r.contains(claim.owner)) && now.Before(n.revive)
}

func (s *play) sweepCandidate(n *npc, now time.Time) *spoilClaim {
	n.mu.Lock()
	defer n.mu.Unlock()
	if !s.canSweepLocked(n, now, s.actor.roster()) || n.revive.Sub(now) < 2*time.Second || !s.sweepFits(n.spoil) {
		return nil
	}
	return n.spoil
}

func (s *play) sweepFits(claim *spoilClaim) bool {
	slots := len(s.bag())
	var weight int64
	for _, v := range s.bag() {
		weight += int64(v.Quantity) * int64(v.def.weight)
	}
	for id, count := range claim.loot {
		d := s.game.defs[id]
		if !d.stackable {
			slots += int(count)
		} else if s.receivingStack(id) == nil {
			slots++
		}
		weight += int64(count) * int64(d.weight)
	}
	return slots <= 100 && weight <= int64(s.base().maxLoad)
}

func (s *play) sweep(n *npc, now time.Time) error {
	return s.finishSweep(n, now, nil)
}

func (s *play) finishSweep(n *npc, now time.Time, h *impact) error {
	n.mu.Lock()
	claim := n.spoil
	r := s.actor.roster()
	if !s.canSweepLocked(n, now, r) || h != nil && h.sweepClaim != claim {
		n.mu.Unlock()
		return s.send(packet{37})
	}
	token := n.corpseToken
	claim.busy = true
	center := n.location()
	n.mu.Unlock()
	defer func() { n.mu.Lock(); claim.busy = false; n.mu.Unlock() }()
	if !s.sweepFits(claim) {
		return s.send(packet{37})
	}
	if r != nil {
		err := s.distributeLoot(r, claim.loot, center, true, nil, token)
		if err == errRefused {
			return s.send(packet{37})
		}
		if err != nil && !errors.Is(err, errPartyCommit) {
			return err
		}
		return s.settleSweep(n, claim, token, h, err, s.syncPartyLoot)
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	committing := false
	err := s.commitExchange(ctx, func(ctx context.Context, q *storage.Queries, _ *sql.Tx) error {
		if err := takeSpoil(ctx, q, token); err != nil {
			return err
		}
		for id, count := range claim.loot {
			if s.game.defs[id].stackable {
				if err := s.give(ctx, q, id, count); err != nil {
					return err
				}
				continue
			}
			for range count {
				if err := s.give(ctx, q, id, 1); err != nil {
					return err
				}
			}
		}
		committing = true
		return nil
	})
	if !committing {
		return s.exchangeResult(err)
	}
	return s.settleSweep(n, claim, token, h, err, func() error {
		return s.exchangeResult(s.loadBags(ctx))
	})
}

// Called only after Commit was attempted. The claim stays busy while checking
// the database, but the NPC mutex must never be held across this round trip.
func (s *play) settleSweep(n *npc, claim *spoilClaim, token string, h *impact, commitErr error, refresh func() error) error {
	if commitErr != nil && s.sweepRolledBack(token, commitErr) {
		// routeReader treats any tick error as a connection failure. Keep the
		// session only for a proven rollback and a successful refusal packet.
		if s.ctx != nil && s.ctx.Err() != nil {
			return errors.Join(commitErr, s.ctx.Err())
		}
		if errors.Is(commitErr, context.Canceled) || errors.Is(commitErr, context.DeadlineExceeded) {
			return commitErr
		}
		now := time.Now()
		if !now.Before(s.sweepWarn) {
			slog.Warn("CT0 Sweeper award rolled back", "party", errors.Is(commitErr, errPartyCommit), "tracked", token != "")
			s.sweepWarn = now.Add(30 * time.Second)
		}
		return s.send(packet{37})
	}
	// An unknown outcome is not permission to award again. A durable, unswept
	// token can still be recovered on restart by loadCorpses.
	n.mu.Lock()
	if n.spoil == claim {
		n.spoil = nil
	}
	n.mu.Unlock()
	if h != nil {
		s.mp -= h.spell.cost
	}
	if commitErr != nil {
		return commitErr
	}
	if h != nil {
		if err := s.send(packet{0x76}.ints(s.selected.ObjectID, 42, h.spell.rank, 1, n.id), s.mana()); err != nil {
			return err
		}
	}
	return refresh()
}

func (s *play) sweepRolledBack(token string, err error) bool {
	if errors.Is(err, pgx.ErrTxCommitRollback) {
		return true
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "40001", "40P01", "23502", "23503", "23505", "23514", "23P01":
			return true
		}
	}
	if token == "" || s.ctx == nil || s.ctx.Err() != nil || s.game == nil || s.game.db == nil {
		return false
	}
	// TakeSpoil changed this very row to swept=true before Commit. A plain
	// MVCC read could still see the old false while that commit is in flight.
	// Lock the live row on the writer and recheck in the original world.
	ctx, cancel := context.WithTimeout(s.ctx, time.Second)
	defer cancel()
	var swept bool
	scanErr := s.game.db.QueryRowContext(ctx, `SELECT swept FROM public.spoil_corpses
 WHERE world_name=current_schema() AND token=$1 AND NOT consumed
 AND expires_at>clock_timestamp() FOR UPDATE`, token).Scan(&swept)
	return scanErr == nil && !swept
}

func (s *play) spoilImpact(h impact, now time.Time) error {
	w, n := h.spell, h.target
	if n != s.visible[s.target] || s.health <= 0 || s.mp < w.cost || distance3(position(s.selected), n.location()) > float64(w.escape)+s.base().radius[s.selected.Sex] || s.game.geo == nil || !s.game.geo.canSeeTarget(position(s.selected), n.location()) {
		return s.send(packet{37})
	}
	if w.id == 42 {
		return s.finishSweep(n, now, &h)
	}
	s.mp -= w.cost
	if err := s.send(packet{0x76}.ints(s.selected.ObjectID, w.id, w.rank, 1, n.id), s.mana()); err != nil {
		return err
	}
	n.mu.Lock()
	if n.hp > 0 && !n.resolving && n.spoil == nil && rand.IntN(100) < 100-int(math.Round(math.Pow(1.3, float64(n.data.Level-w.magicLevel)))) {
		n.spoil = &spoilClaim{owner: s.selected.ObjectID}
		n.provoke(s.actor)
	}
	n.mu.Unlock()
	t, _, weapon := s.attributes()
	return s.attackOrFollow(now, n, t, weapon, nil)
}

// CT0 Spoil.calcSuccess is evaluated separately for every creature.
// Ownership and effect-point threat must refer to the same living NPC.
func (s *play) festivalClaim(n *npc, w *attackSkill, now time.Time, roll func(int) int) int32 {
	if s.actor == nil || !n.monster() || n.castleGuard || n.castleTower || n.dwarfOwner != 0 && n.dwarfOwner != s.actor.id {
		return 0
	}
	// Skill.applyEffects rolls the continuous effect before the instant
	// Spoil check. Resistance or an existing claim cannot suppress the other roll.
	landed := false
	if w.curse != nil {
		power := s.attackPower(w)
		attr := n.elementBonus(&power, now)
		landed = float64(roll(100)) < w.elementChance(n.data, s.game.mods, 0, 1, attr*n.magicDebuffScale(now))
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.hp <= 0 || n.resolving {
		return 0
	}
	if landed {
		n.tickCurses(now)
		n.setCurse(now, w.curse, position(s.selected), s.game.geo)
	}
	s.addSkillHate(n, w)
	// Spoil.calcSuccess uses MAGIC_SUCCESS_RES (default 1 for CT0
	// monsters), independently of the continuous effect's DEBUFF_VULN.
	penalty := float32(math.Pow(1.3, float64(n.data.Level-w.magicLevel)))
	if roll(100) >= 100-int(math.Round(float64(penalty))) {
		return 0
	}
	if n.spoil != nil {
		return 357
	}
	n.spoil = &spoilClaim{owner: s.actor.id}
	return 612
}
