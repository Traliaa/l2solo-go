package interlude

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"l2solo/internal/storage"
)

// ClanFund.offer and ClanFund.keep, adapted to a CT0 clan warehouse.
// Stored funds never count toward the leader's personal upgrade budget.
const bartzFundCap int32 = 2500000
const clanBudgetFlag = "L2SOLO_BARTZ_CLAN_BUDGET"

func bartzFundReserve(level int32) int32 {
	// CT0 living reserve plus one DepositC move's fee.
	return max(18000, 700*level) + 30
}

func bartzFundAmount(cash, level int32) int32 {
	if level < 20 || level > maximumPlayerLevel {
		return 0
	}
	reserve := bartzFundReserve(level)
	if cash <= reserve {
		return 0
	}
	amount := min((cash-reserve)/3, bartzFundCap/6)
	if amount < 1000 {
		return 0
	}
	return amount
}

// CircleAid.budget can only reduce an existing ClanFund offer. The fee
// is reserved here and charged once by the normal warehouse transaction.
func bartzBudgetAmount(cash, level int32) int32 {
	offer := bartzFundAmount(cash, level)
	if offer == 0 || level >= maximumPlayerLevel {
		return 0
	}
	free := cash - bartzFundReserve(level) - (3000 + 120*level)
	amount := min(offer, 15000, max(0, free)/6)
	if amount < 1000 {
		return 0
	}
	return amount
}

func (s *play) bartzFundQuote(cash int32) int32 {
	level := s.base().level
	if s.game.server.ID == 1 && os.Getenv(clanBudgetFlag) == "1" {
		return bartzBudgetAmount(cash, level)
	}
	return bartzFundAmount(cash, level)
}

type bartzClanPledge struct {
	leader, donor *play
	keeper        *npc
	roster        *partyRoster
	now           time.Time
}

// This permit never comes from a packet. Repeat all live checks before the
// transaction and again before writing the two already locked inventories.
func (f *bartzClanPledge) permits(s *play, moves []warehouseMove, offered bag) bool {
	g := s.game
	l, n, r := f.leader, f.keeper, f.roster
	if f.donor != s || l == nil || l == s || g == nil || l.game != g || g.server.ID != 1 || os.Getenv("L2SOLO_BARTZ_CLAN_FUND") != "1" ||
		!l.bartzClanFree(f.now) || !s.bartzClanFree(f.now) || n == nil || n.data == nil || r == nil || len(r.members) != 3 ||
		r.members[0] != l.actor || !slices.Contains(r.members, s.actor) || l.actor.roster() != r || s.actor.roster() != r || r.channelPool || r.campOrder.Load() != nil {
		return false
	}
	if !l.actor.clan.leader || l.actor.bartzClanID() != l.actor.id || s.actor.clan.leader || s.actor.bartzClanID() != l.actor.id ||
		l.actor.clan.name != s.actor.clan.name || l.actor.clan.rank < 1 || s.actor.clan.rank < 1 || s.pageSource != n ||
		!hasBypass(s.page, fmt.Sprintf("npc_%d_DepositC", n.id)) || !g.geo.huntSight(position(s.selected), n.location()) {
		return false
	}
	if id, err := s.warehouseAccess(n, true, false); err != nil || id != l.actor.id {
		return false
	}
	g.mu.Lock()
	online := l.actor.worldHunter && s.actor.worldHunter && g.chat[l.actor] != nil && g.chat[s.actor] != nil && l.actor.deal == nil && s.actor.deal == nil
	for _, a := range r.members {
		if a == nil || !a.worldHunter || a.roster() != r || a.here.Load() == nil || g.chat[a] == nil {
			online = false
		}
	}
	g.mu.Unlock()
	if !online || len(moves) != 1 || len(offered) != 1 || !f.guardClear() {
		return false
	}
	v := s.findItem(57)
	if v == nil || v.CharacterID != s.actor.id || !s.warehouseAllowed(*v, true) {
		return false
	}
	quote := v.InterludeItem
	quote.CharacterID = l.actor.id
	return offered[0].InterludeItem == quote && moves[0].object == v.ObjectID && moves[0].amount > 0 && moves[0].amount == s.bartzFundQuote(v.Quantity)
}

func (f *bartzClanPledge) checkLocked(ctx context.Context, q *storage.Queries, owner int32, stored bag, amount int32) error {
	if owner != f.leader.actor.id || !bartzFundRoom(stored, amount) {
		return errRefused
	}
	live, err := q.LiveClan(ctx, owner)
	if err != nil {
		return err
	}
	if live.Leader != owner || live.Name != f.leader.actor.clan.name || live.Rank < 1 {
		return errRefused
	}
	return f.checkClanBotsOnly(ctx, q, live)
}

func bartzFundRoom(stored bag, amount int32) bool {
	if amount <= 0 || amount > bartzFundCap/6 {
		return false
	}
	total := int64(amount)
	for _, h := range stored {
		if h.ItemID == 57 {
			total += int64(h.Quantity)
		}
	}
	return total <= int64(bartzFundCap)
}

// The warehouse action may be on the initial page or one of its visible
// Chat links. Never synthesize an unoffered bypass or open a player window.
func (s *play) bartzFundKeeper() *npc {
	from := position(s.selected)
	var best *npc
	dist := 251.
	for _, n := range s.visible {
		if n == nil || n.data == nil || n.id <= 0 || n.data.Type != "Warehouse" || s.visible[n.id] != n || n.monster() {
			continue
		}
		d := distance3(from, n.location())
		if d > 250 || d > dist || best != nil && d == dist && n.id >= best.id || !s.game.geo.huntSight(from, n.location()) {
			continue
		}
		best, dist = n, d
	}
	return best
}

func (s *play) bartzFundMenu(n *npc, now time.Time) (bool, error) {
	return s.bartzWarehouseMenu(n, "DepositC", now)
}

func (s *play) bartzWarehouseMenu(n *npc, action string, now time.Time) (bool, error) {
	if err := s.visitCourse(n, dialog(n.data.ID), now); err != nil {
		return false, err
	}
	if s.pageSource != n || s.target != n.id {
		return false, nil
	}
	cmd := fmt.Sprintf("npc_%d_%s", n.id, action)
	if !hasBypass(s.page, cmd) {
		page := 0
		for i, html := range n.data.pages {
			if i > 0 && (page == 0 || i < page) && hasBypass(s.page, fmt.Sprintf("npc_%d_Chat %d", n.id, i)) &&
				hasBypass(strings.ReplaceAll(html, "%objectId%", fmt.Sprint(n.id)), cmd) {
				page = i
			}
		}
		if page == 0 {
			return false, nil
		}
		if err := s.processAt(s.ctx, packet{0x21}.text(fmt.Sprintf("npc_%d_Chat %d", n.id, page)), now); err != nil {
			return false, err
		}
	}
	return s.pageSource == n && hasBypass(s.page, cmd), nil
}

func (w *worldTrio) tryBartzClanFund(now time.Time) (*huntingParty, error) {
	state := &w.clanWork
	if now.Before(state.fund) || !w.bartzClanWorkEnabled("L2SOLO_BARTZ_CLAN_FUND") {
		return nil, nil
	}
	state.fund = now.Add(5 * time.Second)
	for i := range w.parties {
		index := (state.fundTurn + i) % len(w.parties)
		p := w.parties[index]
		lead := w.bartzClanParty(p, now, false)
		if lead == nil || lead.actor.clan.rank < 1 {
			continue
		}
		for _, s := range p.members {
			if s == lead || s.actor.bartzClanID() != lead.actor.id || s.actor.clan.rank < 1 || now.Before(state.paid[s.actor.id]) {
				continue
			}
			v := s.findItem(57)
			if v == nil || v.CharacterID != s.actor.id || !s.warehouseAllowed(*v, true) {
				continue
			}
			amount := s.bartzFundQuote(v.Quantity)
			if amount == 0 {
				continue
			}
			n := s.bartzFundKeeper()
			if n == nil {
				continue
			}
			f := &bartzClanPledge{lead, s, n, s.actor.roster(), now}
			if !f.guardClear() {
				continue
			}
			state.fundTurn = (index + 1) % len(w.parties)
			state.fund = now.Add(15 * time.Second)
			ok, err := s.bartzFundMenu(n, now)
			if err != nil || !ok {
				return nil, err
			}
			quote := *v
			quote.CharacterID = lead.actor.id
			err = s.applyWarehouseTransfer(true, false, []warehouseMove{{v.ObjectID, amount}}, bag{quote}, f)
			s.page, s.pageSource = "", nil
			if errors.Is(err, errRefused) || errors.Is(err, errWarehouseFull) || errors.Is(err, errWarehouseClan) || errors.Is(err, errWarehouseFee) {
				return nil, nil
			}
			if err != nil {
				return nil, err
			}
			if state.paid == nil {
				state.paid = make(map[int32]time.Time)
			}
			state.paid[s.actor.id] = now.Add(30 * time.Minute)
			s.publishPeer()
			return p, nil
		}
	}
	return nil, nil
}
