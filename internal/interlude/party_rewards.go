package interlude

import (
	"context"
	"errors"
	"math"
	"slices"
	"time"

	"l2solo/internal/storage"
)

// Attackable.calculateRewards and Party.distributeXpAndSp, LEVEL cutoff.
// The caller holds npc.mu. Take one immutable membership snapshot per group.
func (n *npc) partyShares(r *partyRoster, total int64, finisher *participant, excess int32, rates rewardRates) []share {
	var damage int64
	var top int32
	var over bool
	var members []share
	for _, a := range r.members {
		if n.tomb != nil && !n.tomb.eligible(a) {
			continue
		}
		d := n.damage[a]

		p := a.here.Load()
		v := a.view.Load()
		if r.channelPool && v != nil {
			top = max(top, v.level)
		}
		if p == nil || v == nil || v.dead || distance3(n.location(), p.point) >= 1500 {
			continue
		}
		if d > 1 {
			damage += d
			over = over || a == finisher
		}
		top = max(top, p.level)
		members = append(members, share{a: a, level: p.level})
	}
	if damage == 0 || total == 0 || absDelta(top, n.data.Level) >= 11 {
		return nil
	}
	var squares int32
	eligible := members[:0]
	for _, m := range members {
		if top-m.level <= 20 {
			eligible = append(eligible, m)
			squares += m.level * m.level
		}
	}
	if squares == 0 {
		return nil
	}
	bonus := [9]float64{1, 1.10, 1.20, 1.30, 1.40, 1.50, 2, 2.1, 2.2}[min(9, len(eligible))-1]
	// In 0.1.27 calculateExpAndSp already apportions damage before partyMul.
	mul := float64(damage) / float64(total)
	xp := math.Trunc(math.Trunc(float64(n.data.Reward.XP)*rates.xp)*mul) * mul
	sp := math.Trunc(math.Trunc(float64(n.data.Reward.SP)*rates.sp)*mul) * mul
	if over && excess > 0 && n.maxHP > 0 {
		xp += math.Round(xp * min(.25, float64(excess)/float64(n.maxHP)))
	}
	for i, m := range eligible {
		portion := float64(m.level*m.level) / float64(squares)
		eligible[i].xp = int64(math.Round(xp * bonus * portion))
		eligible[i].partySP = min(math.MaxInt32, sp*bonus*portion)
		eligible[i].sp = int32(math.Round(eligible[i].partySP))
	}
	return eligible
}

type lootRecipient struct {
	a     *participant
	items bag
}

func (v *lootRecipient) fits(id int32, d itemDef) bool {
	if len(v.items) < 100 {
		return true
	}
	return d.stackable && slices.ContainsFunc(v.items, func(i held) bool { return i.ItemID == id })
}

func partyAllocation(group []*lootRecipient, picker *lootRecipient, mode int32, cursor *int, id, count int32, d itemDef, spoil bool, draw func(int) int) map[*lootRecipient]int32 {
	result := map[*lootRecipient]int32{}
	if id == 57 {
		size := int32(len(group))
		for _, m := range group {
			result[m] = count / size
		}
		if rem := int(count % size); rem > 0 {
			start := draw(len(group))
			for i := range rem {
				result[group[(start+i)%len(group)]]++
			}
		}
		return result
	}
	target := picker
	if !spoil || mode == 2 || mode == 4 {
		switch mode {
		case 1, 2:
			var candidates []*lootRecipient
			for _, v := range group {
				if v.fits(id, d) {
					candidates = append(candidates, v)
				}
			}
			if len(candidates) > 0 {
				target = candidates[draw(len(candidates))]
			}
		case 3, 4:
			for range group {
				*cursor = (*cursor + 1) % len(group)
				v := group[*cursor]
				if v != nil && v.fits(id, d) {
					target = v
					break
				}
			}
		}
	}
	result[target] = count
	return result
}

var errPartyCommit = errors.New("party loot commit outcome unknown")

// Lock the participant rows in character order. Commit the entire pickup or
// sweep before advancing the turn. Only owners reload their live bags.
func (s *play) shareLoot(r *partyRoster, loot map[int32]int32, center point, spoil bool) error {
	return s.shareDrop(r, loot, center, spoil, nil)
}
func (s *play) shareDrop(r *partyRoster, loot map[int32]int32, center point, spoil bool, drop *pile) error {
	return s.distributeLoot(r, loot, center, spoil, drop, "")
}
func (s *play) distributeLoot(r *partyRoster, loot map[int32]int32, center point, spoil bool, drop *pile, token string) error {
	// A ground token authorizes exactly the amount stored in its pile.
	// The allocation map must never add another item or change that amount.
	if drop != nil && (len(loot) != 1 || drop.count <= 0 || loot[drop.item] != drop.count) {
		return errRefused
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	membership := r
	if r == nil {
		// Solo autoloot uses the same inventory lock, slot checks and transaction.
		r = &partyRoster{members: []*participant{s.actor}, cursor: &lootCursor{}}
	}
	r.cursor.mu.Lock()
	defer r.cursor.mu.Unlock()
	if s.actor.party.Load() != membership {
		return errRefused
	}
	var group, ordered []*lootRecipient
	var picker *lootRecipient
	for _, a := range r.members {
		p := a.here.Load()
		if p == nil || a.party.Load() != membership {
			return errRefused
		}
		v := &lootRecipient{a: a}
		if a == s.actor {
			picker = v
		}
		if distance3(center, p.point) <= 1500 {
			group = append(group, v)
			ordered = append(ordered, v)
		} else {
			group = append(group, nil)
		}
	}
	if picker == nil || len(ordered) == 0 || !slices.Contains(ordered, picker) {
		return errRefused
	}
	slices.SortFunc(ordered, func(x, y *lootRecipient) int { return int(x.a.id) - int(y.a.id) })
	tx, err := s.game.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := storage.New(tx)
	if err = takeSpoil(ctx, q, token); err != nil {
		return err
	}
	if drop != nil && drop.saved {
		if err = consumeVisible(ctx, q, drop.token, drop.item, drop.count); err != nil {
			return err
		}
	}
	for _, m := range ordered {
		var key int32
		if err = tx.QueryRowContext(ctx, "SELECT object_id FROM interlude_characters WHERE object_id=$1 AND owner_name=$2 FOR UPDATE", m.a.id, m.a.owner).Scan(&key); err != nil {
			return err
		}
		rows, e := q.ListInterludeItems(ctx, m.a.owner)
		if e != nil {
			return e
		}
		for _, i := range rows {
			if i.CharacterID == key {
				m.items = append(m.items, held{i, s.game.defs[i.ItemID]})
			}
		}
	}
	var notices []partyNotice
	var receipt storage.InterludeItem
	mode, index := s.raidAllocation(r, drop, spoil)
	cursor := *index
	ids := make([]int32, 0, len(loot))
	for id := range loot {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		d, ok := s.game.defs[id]
		if !ok || loot[id] <= 0 {
			return errRefused
		}
		pool := group
		if id == 57 || mode <= 2 {
			pool = slices.DeleteFunc(slices.Clone(group), func(m *lootRecipient) bool { return m == nil })
		}
		// A non-stackable spoil can contain multiple separate items.
		amount := loot[id]
		if !d.stackable {
			amount = 1
		}
		allocation := partyAllocation(pool, picker, mode, &cursor, id, loot[id], d, spoil, s.pathRoll)
		for _, m := range ordered {
			n := allocation[m]
			if n == 0 {
				continue
			}
			if drop != nil && s.game.autoLoot && d.weight > 0 {
				var limit int32
				if m.a == s.actor {
					limit = s.base().maxLoad
				} else if view := m.a.view.Load(); view != nil {
					limit = view.maxLoad
				}
				if !fitsLootWeight(m.items, limit, d, n) {
					return errRefused
				}
			}
			notices = append(notices, partyNotice{m.a, id, n})
			if d.stackable {
				amount = n
			}
			recipient := &play{game: s.game, user: m.a.owner, selected: &character{ObjectID: m.a.id}}
			recipient.bags = map[int32]bag{m.a.id: m.items}
			for ; n > 0; n -= amount {
				if !m.fits(id, d) {
					return errRefused
				}
				var capture *storage.InterludeItem
				if s.qaPilot && membership == nil && drop != nil && drop == s.qaCrystal.drop && id == drop.item && !d.stackable && loot[id] == 1 && m.a == s.actor {
					capture = &receipt
				}
				if err = recipient.giveWithReceipt(ctx, q, id, amount, capture); err != nil {
					return err
				}
				if !d.stackable || recipient.receivingStack(id) == nil {
					m.items = append(m.items, held{storage.InterludeItem{ItemID: id, Quantity: amount, EquippedSlot: -1}, d})
				}
			}
		}
	}
	if err = tx.Commit(); err != nil {
		return errors.Join(errPartyCommit, err)
	}
	if receipt.ObjectID > 0 {
		s.qaReceiveDrop(drop, receipt)
	}
	*index = cursor
	s.game.mu.Lock()
	for _, v := range notices {
		v.a.lootDirty.Store(true)
		v.send(s.game, r, spoil)
	}
	s.game.mu.Unlock()
	return nil
}
func (s *play) syncPartyLoot() error {
	if err := s.syncAmbition(); err != nil {
		return err
	}
	if s.actor == nil || !s.actor.lootDirty.Swap(false) {
		return nil
	}
	craft := s.actor.craftsman.Load()
	if craft != nil && !craft.dirty.Swap(false) {
		craft = nil
	}
	// Snapshot notifications before the inventory read. A concurrent grant
	// that arrives later sets lootDirty again for the next tick.
	pending := [7 + len(baitRoutes) + len(s.actor.formal)]struct {
		id    int32
		run   *sealRun
		ready bool
	}{{3, s.actor.seal.Load(), false}, {32, s.actor.herbs.Load(), false}}
	for i := range s.actor.bait {
		pending[i+2].id = int32(50 + i)
		pending[i+2].run = s.actor.bait[i].Load()
	}
	for _, d := range formalHunts {
		p := &pending[2+len(baitRoutes)+int(d.quest-34)]
		p.id = d.quest
		p.run = s.actor.formal[d.quest-34].Load()
	}
	pending[len(pending)-5].id, pending[len(pending)-5].run = 118, s.actor.oath.Load()
	pending[len(pending)-4].id, pending[len(pending)-4].run = 117, s.actor.ocean.Load()
	pending[len(pending)-3].id, pending[len(pending)-3].run = 111, s.actor.elrokian.Load()
	pending[len(pending)-2].id, pending[len(pending)-2].run = 38, s.actor.fangs.Load()
	pending[len(pending)-1].id, pending[len(pending)-1].run = 39, s.actor.invaders.Load()
	for i, v := range pending {
		if v.run == nil || !v.run.dirty.Swap(false) {
			pending[i].run = nil
			continue
		}
		pending[i].ready = v.run.ready.Load()
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	if err := s.loadBags(ctx); err != nil {
		if craft != nil {
			craft.dirty.Store(true)
		}
		for _, v := range pending {
			if v.run != nil {
				v.run.dirty.Store(true)
			}
		}
		s.actor.lootDirty.Store(true)
		return err
	}
	var msgs []packet
	if craft != nil && s.actor.craftsman.Load() == craft && s.journal[103] > 0 {
		sound := "ItemSound.quest_itemget"
		if s.journal[103] != craft.stage {
			s.journal[103] = craft.stage
			sound = "ItemSound.quest_middle"
		}
		msgs = append(msgs, packet{0x98}.ints(0).text(sound).zero(24))
	}
	for _, v := range pending {
		if v.run == nil {
			continue
		}
		if v.id == 118 {
			if v.ready && s.actor.oath.Load() == v.run && s.journal[118] == v.run.stage {
				s.journal[118] = 6
				msgs = append(msgs, packet{0x98}.ints(0).text("ItemSound.quest_middle").zero(24))
			}
			continue
		}
		stage := int32(1)
		if v.id == 38 || v.id == 39 || v.id == 117 || v.id == 111 {
			stage = v.run.stage
		}
		if v.id == 32 {
			stage = 3
		}
		for _, d := range formalHunts {
			if v.id == d.quest {
				stage = d.stage
				break
			}
		}
		if (v.id != 117 && v.id != 111 && v.id != 39 && v.id != 32 && (v.id < 34 || v.id > 36)) || !v.ready {
			msgs = append(msgs, packet{0x98}.ints(0).text("ItemSound.quest_itemget").zero(24))
		}
		if v.ready && s.journal[v.id] == stage {
			s.journal[v.id] = stage + 1
			if v.id == 117 {
				s.actor.ocean.CompareAndSwap(v.run, nil)
			}
			if v.id == 111 {
				s.actor.elrokian.CompareAndSwap(v.run, &sealRun{stage: stage + 1})
			}
			msgs = append(msgs, packet{0x98}.ints(0).text("ItemSound.quest_middle").zero(24))
		}
	}
	if len(msgs) > 0 {
		return s.send(append(msgs, s.journal.list(), s.bag().list(0), s.info())...)
	}
	return s.send(s.bag().list(0), s.info())
}
func (s *play) partyPickup(r *partyRoster, v *pile, source int32) error {
	err := s.shareDrop(r, map[int32]int32{v.item: v.count}, position(s.selected), false, v)
	g := &s.game.ground
	g.Lock()
	if err == nil && s.writes != nil && s.writes.solo != nil {
		v.picker = s.actor
	}
	if err == nil || errors.Is(err, errPartyCommit) {
		delete(g.items, v.id)
	} else {
		v.claimed = false
	}
	g.Unlock()
	if errors.Is(err, errRefused) {
		return s.send(packet{37})
	}
	if err != nil {
		return err
	}
	delete(s.seen, v.id)
	if err = s.send(v.appendPickup(nil, source)...); err != nil {
		return err
	}
	return s.syncPartyLoot()
}

type partyNotice struct {
	a           *participant
	item, count int32
}

// Game.mu protects recipient queues. Notifications follow a successful commit.
func (v partyNotice) send(g *Game, r *partyRoster, spoil bool) {
	if v.item == 57 {
		g.partySend(v.a, packet{0x64}.ints(52, 1, 1, v.count))
		return
	}
	id := int32(300)
	if spoil {
		id = 609
	}
	own := packet{0x64}.ints(30, 1, 3, v.item)
	other := packet{0x64}.ints(id, 2, 0).text(v.a.name).ints(3, v.item)
	if v.count > 1 {
		own = packet{0x64}.ints(29, 2, 3, v.item, 1, v.count)
		other = packet{0x64}.ints(id-1, 3, 0).text(v.a.name).ints(3, v.item, 1, v.count)
	}
	for _, m := range r.members {
		if m == v.a {
			g.partySend(m, own)
		} else {
			g.partySend(m, other)
		}
	}
}
