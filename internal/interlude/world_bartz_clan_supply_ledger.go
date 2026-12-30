package interlude

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"l2solo/internal/storage"
)

const clanLedgerFlag = "L2SOLO_BARTZ_CLAN_LEDGER"

func supplyBounds(item int32) (reserve, limit int32) {
	if item == clanPotion {
		return 10, 20
	}
	return 50, 100
}

// CT0 regular SS, regular SpS and arrows only. The pouch's preferred
// magic grades may be blessed, so require the actual regular handler.
func (s *play) supplyUnit(item int32) int32 {
	d := s.game.defs[item]
	if !d.stackable || d.noTrade || d.temporary || d.weight < 0 {
		return 0
	}
	if item == clanPotion {
		if d.potion != nil && d.potion.Power > 0 {
			return 1
		}
		return 0
	}
	grade, ok := shotGrade[d.grade]
	if !ok && d.grade != "" && d.grade != "NONE" || !wearableGrade(d.grade, s.base().level) {
		return 0
	}
	if d.arrow {
		if item != [...]int32{17, 1341, 1342, 1343, 1344, 1345}[grade] {
			return 0
		}
		for _, v := range s.bag() {
			if v.EquippedSlot == 7 && v.def.bow && !v.def.nonCombatRod && v.def.grade == d.grade {
				return 1
			}
		}
		return 0
	}
	pouch := s.shotPouch()
	if pouch.cost <= 0 || pouch.cost > 60 || s.usableCharge(item, pouch.kind) != pouch.cost {
		return 0
	}
	if pouch.kind == 1 && item == pouch.preferred && d.handler == "SoulShots" ||
		pouch.kind == 2 && item == 2509+int32(grade) && d.handler == "SpiritShot" {
		return pouch.cost
	}
	return 0
}

func (s *play) needsSupply(item int32) bool {
	d := s.game.defs[item]
	for _, v := range s.bag() {
		if v.ItemID == item || d.arrow && (v.EquippedSlot == 8 || v.def.arrow && v.def.grade == d.grade) {
			return false
		}
	}
	if k := d.shot(); k > 0 && (s.shots.loaded[k] != 0 || s.shotPouch().stock != 0) {
		return false
	}
	return true
}

func (m *bartzSupplyMove) chooseSupply(stored bag) int32 {
	var best int32
	for _, h := range stored {
		item := h.ItemID
		reserve, _ := supplyBounds(item)
		if h.Quantity <= reserve {
			continue
		}
		unit := m.mate.supplyUnit(item)
		if unit <= 0 || h.Quantity-reserve < unit || !m.mate.needsSupply(item) {
			continue
		}
		if v, ok := m.lead.supplyStackFor(stored, m.lead.actor.id, item); !ok || v == nil {
			continue
		}
		if m.mate.game.defs[item].arrow {
			return item
		}
		if best == 0 || best == clanPotion {
			best = item
		}
	}
	return best
}

type clanLedgerRow struct {
	leader, object, item, initial, issued, returned int32
	owner, clan                                     string
	members                                         [3]int32
	owners                                          [3]string
	at                                              time.Time
}

func (p *huntingParty) supplyOwners() (names [3]string) {
	for i, s := range p.members {
		names[i] = s.user
	}
	return
}

type clanLedgerReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// The first read only chooses which keeper action to open. After locking
// both characters and their bags, repeat the read before changing stock.
func latestClanIssue(ctx context.Context, db clanLedgerReader, id int32) (clanLedgerRow, error) {
	var r clanLedgerRow
	err := db.QueryRowContext(ctx, `SELECT leader,clan_name,owner_name,member_1,member_2,member_3,owner_1,owner_2,owner_3,
 item_id,object_id,initial_quantity,issued,returned,issued_at FROM public.bot_clan_issues
 WHERE actor=$1 ORDER BY issued_at DESC LIMIT 1`, id).Scan(&r.leader, &r.clan, &r.owner, &r.members[0], &r.members[1], &r.members[2], &r.owners[0], &r.owners[1], &r.owners[2], &r.item, &r.object, &r.initial, &r.issued, &r.returned, &r.at)
	if errors.Is(err, sql.ErrNoRows) {
		return clanLedgerRow{}, nil
	}
	return r, err
}

func (r clanLedgerRow) active(now time.Time) bool {
	return !r.at.IsZero() && now.Before(r.at.Add(30*time.Minute))
}

func (r clanLedgerRow) surplus(m *bartzSupplyMove) int32 {
	b, p, l := m.mate, m.party, m.lead
	if !r.active(m.now) || m.now.Before(r.at.Add(5*time.Minute)) || r.returned != 0 || r.initial != 0 || r.owner != b.user || r.leader != l.actor.id ||
		r.clan != l.actor.clan.name || r.members != p.supplyMembers() || r.owners != p.supplyOwners() || b.count(57) < max(18000, 700*b.base().level)+30 {
		return 0
	}
	v, ok := b.supplyStackFor(b.bag(), b.actor.id, r.item)
	reserve, limit := supplyBounds(r.item)
	if !ok || v == nil || v.ObjectID != r.object || v.Quantity > r.issued || r.issued > limit || b.supplyUnit(r.item) <= 0 {
		return 0
	}
	return max(0, v.Quantity-reserve)
}

func (w *worldTrio) supplyLedgerClan(p *huntingParty, l *play, now time.Time) (bool, error) {
	n := l.bartzFundKeeper()
	if n == nil || l.actor.clan.rank < 1 {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(l.ctx, 3*time.Second)
	defer cancel()
	var fresh []*bartzSupplyMove
	for _, b := range p.members {
		if b == l || !peerNear(l, b) || b.bartzFundKeeper() != n || b.actor.clan.rank < 1 {
			continue
		}
		r, err := latestClanIssue(ctx, w.g.db, b.actor.id)
		if err != nil {
			return false, err
		}
		m := &bartzSupplyMove{ledger: true, party: p, lead: l, mate: b, visitor: l, keeper: n, action: "WithdrawC", now: now}
		if !r.active(now) {
			fresh = append(fresh, m)
			continue
		}
		if back := r.surplus(m); back > 0 {
			m.back, m.item = back, r.item
			return m.transfer(w)
		}
	}
	for _, m := range fresh {
		ok, err := m.transfer(w)
		if ok || err != nil && !goodsRejected(err) {
			return ok, err
		}
	}
	return false, nil
}

func (m *bartzSupplyMove) postLedger(ctx context.Context, tx *sql.Tx, q *storage.Queries, a, z *play, stored bag) error {
	l, b, p := m.lead, m.mate, m.party
	// LockMarketPair serializes first issues even when no receipt exists.
	r, err := latestClanIssue(ctx, tx, b.actor.id)
	if err != nil {
		return err
	}
	var result sql.Result
	if m.back > 0 {
		if r.item != m.item || r.surplus(m) != m.back {
			return errRefused
		}
		if err = m.deposit(ctx, tx, q, z, stored); err != nil {
			return err
		}
		result, err = tx.ExecContext(ctx, `UPDATE public.bot_clan_issues SET returned=$3,returned_at=$4
 WHERE actor=$1 AND issued_at=$2 AND returned=0 AND object_id=$5`, b.actor.id, r.at, m.back, m.now, r.object)
	} else {
		if r.active(m.now) {
			return errRefused
		}
		m.item = m.chooseSupply(stored)
		if m.item == 0 {
			return errRefused
		}
		if err = m.withdraw(ctx, tx, q, a, z, stored); err != nil {
			return err
		}
		v := z.findItem(m.item)
		if v == nil || v.ObjectID <= 0 || v.CharacterID != b.actor.id {
			return errRefused
		}
		ids, names := p.supplyMembers(), p.supplyOwners()
		result, err = tx.ExecContext(ctx, `INSERT INTO public.bot_clan_issues
 (actor,owner_name,leader,clan_name,member_1,member_2,member_3,owner_1,owner_2,owner_3,item_id,object_id,initial_quantity,issued,issued_at)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,0,$13,$14) ON CONFLICT DO NOTHING`,
			b.actor.id, b.user, l.actor.id, l.actor.clan.name, ids[0], ids[1], ids[2], names[0], names[1], names[2], m.item, v.ObjectID, v.Quantity, m.now)
	}
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return errRefused
	}
	return nil
}
