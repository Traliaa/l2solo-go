package interlude

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"l2solo/internal/storage"
)

const clanRecoveryFlag = "L2SOLO_BARTZ_CLAN_RECOVERY"

// RecoveryPlan.scroll, restricted to playable CT0 levels and recoverPenalty.
func clanRecoveryItem(level int32) int32 {
	if level < 1 || level >= maximumPlayerLevel {
		return 0
	}
	for i, limit := range [...]int32{20, 40, 52, 61, 76, maximumPlayerLevel} {
		if level < limit {
			return 8594 + int32(i)
		}
	}
	return 0
}

func (w *worldTrio) clanRecoveryScroll(s *play, now time.Time) *held {
	if s.raidPenalty < 1 || s.raidPenalty > 15 || now.Before(s.recoveryReady) || !s.bartzClanFree(now) {
		return nil
	}
	id := clanRecoveryItem(s.base().level)
	v := s.findItem(id)
	// The CT0 supply ledger never issues scrolls. Also reject an object
	// still referenced by an in-memory receipt.
	if id == 0 || v == nil || v.CharacterID != s.actor.id || v.ObjectID <= 0 || v.Quantity <= 0 || v.EquippedSlot != -1 || w.clanPlans.issued[s.actor.id].object == v.ObjectID {
		return nil
	}
	return v
}

func (w *worldTrio) recoverClanMember(p *huntingParty, l *play, now time.Time) (bool, error) {
	if run := w.clanPlans.run; run != nil && run.party == p {
		return false, nil
	}
	for _, s := range p.members {
		v := w.clanRecoveryScroll(s, now)
		if v == nil {
			continue
		}
		guard := bartzClanPledge{leader: l, donor: s, roster: l.actor.roster(), now: now}
		if !guard.clanSafe() {
			return false, nil
		}
		before, rank := v.InterludeItem, s.raidPenalty
		ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
		defer cancel()
		// Preflight only. The normal UseItem transaction owns the actual
		// decrement and compares owner, object, item and stack size again.
		err := s.commitExchange(ctx, func(ctx context.Context, q *storage.Queries, _ *sql.Tx) error {
			if err := s.lockGoods(ctx, q); err != nil {
				return err
			}
			return p.verifyBartzClan(ctx, q, l)
		})
		if err != nil {
			return false, err
		}
		v = w.clanRecoveryScroll(s, now)
		if v == nil || v.InterludeItem != before || s.raidPenalty != rank || w.bartzClanParty(p, now, false) != l || !guard.clanSafe() {
			return false, nil
		}
		if err := s.processAt(s.ctx, packet{0x14}.ints(before.ObjectID, 0), now); err != nil {
			return false, err
		}
		qty := s.count(before.ItemID)
		if qty == before.Quantity && s.raidPenalty == rank {
			return false, nil
		}
		if qty != before.Quantity-1 || s.raidPenalty != rank-1 {
			return false, errors.New("inconsistent CT0 recovery scroll result")
		}
		return true, nil
	}
	return false, nil
}
