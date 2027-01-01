// Adapted from CT0 Attackable.calculateRewards, Npc.dropItem, DropProtection,
// PlayerAI.thinkPickUp and the item packets. See NOTICE.
package interlude

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"l2solo/internal/storage"
)

func nearCell(a, b point) bool {
	return absDelta(a.x, b.x) <= 1 && absDelta(a.y, b.y) <= 1 && absDelta(a.z, b.z) <= 1
}
func distance3(a, b point) float64 {
	return math.Hypot(math.Hypot(float64(a.x-b.x), float64(a.y-b.y)), float64(a.z-b.z))
}

type presence struct {
	point
	level int32
}
type participant struct {
	publicParty     *publicPartyRequest // One private request, guarded by Game.mu.
	world           *peerIndex          // Fixed before publication for the lifetime of this session.
	ambitionDirty   atomic.Bool
	tombMove        sync.Mutex
	tombMoving      bool
	meat            atomic.Pointer[meatInbox]
	formal          [3]atomic.Pointer[sealRun]
	herbs           atomic.Pointer[sealRun]
	fangs, invaders atomic.Pointer[sealRun]
	relics          atomic.Pointer[sealRun]
	craftsman       atomic.Pointer[sealRun]
	elrokian        atomic.Pointer[sealRun]
	ocean           atomic.Pointer[sealRun]
	oath            atomic.Pointer[sealRun]
	questRadius     int
	questDwarf      bool
	bait            [len(baitRoutes)]atomic.Pointer[sealRun]
	seal            atomic.Pointer[sealRun]
	raise           atomic.Pointer[partyRaise]
	gmRequests      chan gmRequest
	offenseUntil    atomic.Int64 // Unix nanoseconds. Concurrent hits can only extend combat.
	goods           chan goodsRequest
	deal            *tradeEnd // Game.mu
	tradeClosed     bool      // Game.mu
	mapBot          bool      // Immutable after entry, independent of character and account names.
	worldHunter     bool      // Game.mu, chat routing excludes local solo companions.
	localSocial
	indexed     bool // Written and read only by the owning session.
	cellSlot    int  // guarded by peerIndex.mu
	pkChanged   atomic.Bool
	allyInvite  *allyInvitation
	allyID      allianceIdentity
	allyRefresh atomic.Bool
	clanInvite  clanInvitation
	clan        clanRecord
	field       atomic.Pointer[NobleField]
	request     practiceRequest // protected by Game.mu
	match       atomic.Pointer[matchSeat]
	petChanged  atomic.Bool
	penance     atomic.Pointer[storage.Penance]
	clanUpdate  atomic.Pointer[clanRecord]
	matchState
	master        *participant
	party         atomic.Pointer[partyRoster]
	pendingInvite atomic.Bool
	partyEffects  atomic.Pointer[packet]
	invite        *invitation    // Game.mu
	pact          *bartzPact     // Game.mu, last invitation from this hunter to a player
	standing      *bartzStanding // Game.mu, current chat session only
	lootDirty     atomic.Bool
	petDirty      atomic.Bool
	shields       shieldInbox
	view          atomic.Pointer[peerView]
	name          string
	profession    int32
	id            int32
	owner         string
	here          atomic.Pointer[presence]
	progress      atomic.Pointer[storage.AwardInterludeRow]
}
type share struct {
	partySP float64 // PlayerStat rounds after the pet split.
	a       *participant
	level   int32
	xp      int64
	sp      int32
	dragons []dragonHit
	penance *storage.Penance
}

func (n *npc) split() ([]share, int32) { return n.splitKill(nil, 0) }
func (n *npc) splitKill(finisher *participant, excess int32) ([]share, int32) {
	return n.splitRated(finisher, excess, rewardRates{1, 1, 1, 1})
}
func (n *npc) splitRated(finisher *participant, excess int32, rates rewardRates) (shares []share, owner int32) {
	var total, highest int64
	for a, damage := range n.damage {
		p := a.here.Load()
		if damage <= 1 || p == nil || n.tomb != nil && !n.tomb.eligible(a) || distance3(n.location(), p.point) > 1500 {
			continue
		}
		total += damage
		if damage > highest {
			owner = a.id
			highest = damage
		}
		shares = append(shares, share{a: a, level: p.level, penance: a.penanceTarget()})
	}
	var parties []*partyRoster
	solo := shares[:0]
	for _, m := range shares {
		if r := m.a.party.Load(); r != nil {
			if !slices.Contains(parties, r) {
				parties = append(parties, r)
			}
		} else {
			solo = append(solo, m)
		}
	}
	shares = solo
	for i := range shares {
		v := &shares[i]
		delta := v.level - n.data.Level
		rate := math.Pow(5.0/6.0, float64(max(0, delta-5)))
		damage := n.damage[v.a]
		xp := float64(n.data.Reward.XP*damage/total) * rate
		if v.a == finisher && excess > 0 && n.maxHP > 0 {
			xp += xp * min(0.25, float64(excess)/float64(n.maxHP))
		}
		v.xp = int64(min(float64(1<<63-1024), math.Round(xp*rates.xp)))
		var dragonDamage int64
		for _, h := range n.dragonHits[v.a] {
			dragonDamage += h.damage
			petRate := math.Pow(5.0/6.0, float64(max(0, h.level-n.data.Level-5)))
			h.gain = int64(min(float64(h.cap), math.Round(float64(n.data.Reward.XP)*float64(h.damage)/float64(total)*rates.xp*petRate)))
			if h.gain > 0 {
				v.dragons = append(v.dragons, h)
			}
		}
		if dragonDamage > 0 {
			damage = max(0, damage-dragonDamage)
			v.xp = int64(math.Round(float64(v.xp) * float64(damage) / float64(n.damage[v.a])))
		}
		v.sp = int32(min(math.MaxInt32, float64(int64(n.data.Reward.SP)*damage/total)*rate*rates.sp))
	}
	var pools []*partyRoster
	for _, r := range parties {
		var credit int64
		for _, a := range r.members {
			if d := n.damage[a]; d > 1 && (n.tomb == nil || n.tomb.eligible(a)) {
				credit += d
			}
		}
		if credit > highest && (n.tomb == nil || n.tomb.eligible(r.members[0])) {
			owner = r.members[0].id
			highest = credit
		}
		if view := r.members[0].looters.Load(); view != nil && n.tomb == nil {
			r = &view.pool
		}
		if !slices.Contains(pools, r) {
			pools = append(pools, r)
			shares = append(shares, n.partyShares(r, total, finisher, excess, rates)...)
		}
	}
	slices.SortFunc(shares, func(a, b share) int { return int(a.a.id) - int(b.a.id) })
	return
}
func (s *play) award(shares []share, firstKill bool, death *storage.CommitRaidDeathParams) error {
	return s.awardKill(shares, firstKill, death, nil, nil)
}
func (s *play) awardKill(shares []share, firstKill bool, death *storage.CommitRaidDeathParams, drops []*pile, corpse *spoilRecord) error {
	return s.commitKill(shares, firstKill, death, drops, corpse, nil)
}
func (s *play) commitKill(shares []share, firstKill bool, death *storage.CommitRaidDeathParams, drops []*pile, corpse *spoilRecord, event *tombKill) error {
	if event == nil && death == nil && len(shares) == 0 && !firstKill && len(drops) == 0 && corpse == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	tx, err := s.game.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := s.game.q.WithTx(tx)
	if death != nil {
		changed, e := q.CommitRaidDeath(ctx, *death)
		if e != nil {
			return e
		}
		if changed != 1 {
			return errors.New("raid already on cooldown")
		}
	}
	if firstKill {
		changed, e := q.AdvanceTutorial(ctx, storage.AdvanceTutorialParams{ObjectID: s.selected.ObjectID, OwnerName: s.user, PreviousStage: 1, NextStage: 2})
		if e != nil {
			return e
		}
		if changed != 1 {
			return errors.New("tutorial kill state changed")
		}
	}
	results := make([]storage.AwardInterludeRow, len(shares))
	var gained []*participant
	for i, r := range shares {
		if s.career != nil {
			changed, e := s.awardPet(ctx, tx, &r)
			if e != nil {
				return e
			}
			if changed {
				gained = append(gained, r.a)
			}
		}
		results[i], err = q.GrantExperience(storage.WithPenance(ctx, r.penance), storage.AwardInterludeParams{ObjectID: r.a.id, OwnerName: r.a.owner, GainXp: r.xp, GainSp: r.sp})
		if err != nil {
			return err
		}
	}
	for _, r := range shares {
		for _, h := range r.dragons {
			if err = h.awardDragon(ctx, tx, r.a.id); err != nil {
				return err
			}
		}
	}
	if corpse != nil {
		if err = saveCorpses(ctx, q, []*spoilRecord{corpse}); err != nil {
			return err
		}
	}
	if err = saveKillDrops(ctx, q, drops); err != nil {
		return err
	}
	if event != nil {
		if err = event.write(ctx, q, tx, s.game.server.ID); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		var committed bool
		var probeErr error
		switch {
		case event != nil:
			committed, probeErr = event.r.committed(ctx, s.game, event.next)
		case len(drops) > 0 || corpse != nil:
			committed, probeErr = s.game.killCommitted(ctx, drops, corpse)
		default:
			return err
		}
		if probeErr != nil {
			return errors.Join(errKillUnknown, err, probeErr)
		}
		if !committed {
			return err
		}
	}
	for i, r := range shares {
		if len(r.dragons) > 0 || r.penance != nil {
			r.a.petChanged.Store(true)
		}
		r.a.publishAward(results[i])
	}
	for _, a := range gained {
		a.petDirty.Store(true)
	}
	return nil
}
func (a *participant) publishAward(result storage.AwardInterludeRow) {
	for {
		old := a.progress.Load()
		if old != nil && old.Xp >= result.Xp && old.Sp >= result.Sp {
			break
		}
		if a.progress.CompareAndSwap(old, &result) {
			break
		}
	}
}

type pile struct {
	recovered     bool // Published after restart or an expired auto-loot delivery.
	raidLoot      *bartzRaidLoot
	token         string
	saved, saving bool
	picker        *participant // Set under lootStore lock only after a committed pickup.
	raidDrop      bool
	item, stack   int32
	duration      time.Duration
	point
	id, owner, source, count int32
	at                       time.Time
	claimed                  bool
}
type lootStore struct {
	pending   []pendingLoot
	restored  bool
	uncertain map[string]soloPickup
	sync.Mutex
	next  int32
	items map[int32]*pile
}

// Keep unpublished rolls private until the transaction awarding XP commits.
func planDrops(n *npc, owner int32, now time.Time, level int32, pack *gamePack, rates rewardRates, draw func() float64) []*pile {
	if draw == nil {
		draw = rand.Float64
	}
	var drops []*pile
	for _, item := range n.data.rollRated(level, draw, rates.drop) {
		drops = append(drops, planPile(n, owner, now, item.ID, rates.amount(item.ID, item.Min+rand.Int32N(item.Max-item.Min+1)), pack))
	}
	return drops
}

func (g *lootStore) publish(drops []*pile) {
	if len(drops) == 0 {
		return
	}
	g.Lock()
	defer g.Unlock()
	g.publishLocked(drops)
}
func (g *lootStore) publishLocked(drops []*pile) {
	if g.items == nil {
		g.items = map[int32]*pile{}
	}
	g.next = max(g.next, 0x30000000)
	for _, v := range drops {
		g.next++
		v.id = g.next
		g.items[v.id] = v
	}
}

func planPile(n *npc, owner int32, now time.Time, id, count int32, pack *gamePack) *pile {
	origin := n.location()
	p := origin
	p.x += rand.Int32N(141) - 70
	p.y += rand.Int32N(141) - 70
	p.z += 20
	// Item.dropMe clips the random scatter back to reachable terrain.
	if pack.geo != nil {
		p = pack.geo.getValidLocation(origin, p, geoPolicy{pathfinding: true})
	}
	defs := pack.defs
	v := &pile{raidDrop: n.raid != nil && n.raid.boss == n, point: p, owner: owner, source: n.id, item: id, count: count, at: now, duration: 5 * time.Minute}
	if n.raid != nil {
		v.raidLoot = n.bartzLootSnapshot(owner)
	}
	if defs[v.item].stackable {
		v.stack = 1
	}
	v.token = newDropToken()
	v.saved = true
	return v
}

// CT0 Item.pickupMe broadcasts GetItem, then World.removeVisibleObject
// sends DeleteObject for the ground object (not the inventory stack).
func (v *pile) appendPickup(out []packet, source int32) []packet {
	return append(out, packet{13}.ints(source, v.id, v.x, v.y, v.z), packet{18}.ints(v.id, 0))
}

func (s *play) syncLoot(now time.Time) error {
	// The local world indexes owned drops once after reward settlement.
	if s.writes != nil {
		return nil
	}
	if s.game.autoLoot {
		if err := s.autoCollect(now); err != nil {
			return err
		}
	}
	g := &s.game.ground
	if s.dir != nil || s.worldBot {
		if err := s.saveVisible(now); err != nil {
			return err
		}
	}
	next := map[int32]*pile{}
	var out []packet
	g.Lock()
	for id, v := range g.items {
		if !v.claimed && now.Sub(v.at) >= v.duration {
			delete(g.items, id)
			continue
		}
		if (s.dir != nil || s.worldBot) && !v.saved && s.game.defs[v.item].herb == nil {
			continue
		}
		k := cellID(v.point)
		if !nearCell(k, s.cell) {
			continue
		}
		next[id] = v
		if s.seen[id] == nil {
			if s.visible[v.source] != nil && s.entered.Before(v.at) {
				out = append(out, packet{12}.ints(v.source, id, v.item, v.x, v.y, v.z, v.stack, v.count, 1))
			} else {
				out = append(out, packet{11}.ints(id, v.item, v.x, v.y, v.z, v.stack, v.count, 0))
			}
		}
	}
	for id, v := range s.seen {
		if next[id] == nil {
			if a := v.picker; a != nil && s.peers[a.id].actor == a && a.here.Load() != nil {
				out = v.appendPickup(out, a.id)
			} else {
				out = append(out, packet{18}.ints(id, 0))
			}
		}
	}
	g.Unlock()
	s.seen = next
	return s.send(out...)
}
func (s *play) pick(id int32, now time.Time) error {
	// CT0 WorldObject.onAction releases client input even on success.
	// GetItem animates the pickup but does not acknowledge the click.
	if err := s.collectPile(id, now); err != nil {
		return err
	}
	return s.send(packet{0x25})
}
func (s *play) collectPile(id int32, now time.Time) error {
	if err := s.send(s.stopMoving()); err != nil {
		return err
	}
	g := &s.game.ground
	c := s.selected
	g.Lock()
	v := g.items[id]
	roster := s.actor.roster()
	if v == nil || v.claimed || v.saving || (v.token != "" && !v.saved) || ((s.dir != nil || s.worldBot) && (s.seen[id] != v || !v.saved && s.game.defs[v.item].herb == nil)) || now.Sub(v.at) >= v.duration || v.owner != 0 && v.owner != c.ObjectID && !roster.contains(v.owner) && v.protected(now) || !s.withinPickupRange(v.point) {
		g.Unlock()
		return nil
	}
	if s.game.autoLoot && roster == nil && s.game.defs[v.item].herb == nil && !s.canReceivePile(v) {
		g.Unlock()
		return nil
	}
	v.claimed = true
	g.Unlock()
	if s.actor != nil && s.game.defs[v.item].herb == nil {
		if r := roster; r != nil {
			if s.writes != nil && s.writes.solo != nil && s.writes.solo.partyLoot != nil && s.writes.solo.partyLoot(s, r, v) {
				return nil
			}
			return s.partyPickup(r, v, s.actor.id)
		}
	}
	if s.writes != nil && v.item == 57 {
		s.writes.pickups = append(s.writes.pickups, pendingPickup{s: s, drop: v})
		return nil
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	def := s.game.defs[v.item]
	b := s.bag()
	i := slices.IndexFunc(b, func(i held) bool { return def.stackable && i.ItemID == v.item })
	var row storage.InterludeItem
	var err error
	var reserved bool
	if def.herb != nil && v.saved {
		err = consumeVisible(ctx, s.game.q, v.token, v.item, v.count)
	} else if def.herb == nil {
		p := soloPickup{OwnerName: s.user, CharacterID: c.ObjectID, ItemID: v.item, Amount: v.count}
		if i >= 0 {
			p.StackID = b[i].ObjectID
		}
		if s.dir == nil && !s.worldBot && !v.saved {
			row, err = p.write(ctx, s.game.q)
		} else {
			row, reserved, err = s.game.reserveAndDeliver(ctx, p, v.token)
		}
	}
	g.Lock()
	if err == nil || reserved {
		delete(g.items, id)
		if s.writes != nil && s.writes.solo != nil {
			v.picker = s.actor
		}
	} else {
		v.claimed = false
	}
	g.Unlock()
	if err != nil {
		return err
	}
	delete(s.seen, id)
	if def.herb != nil {
		return s.applyHerb(v, def.herb, now)
	}
	if i < 0 {
		if s.qaPilot {
			s.qaReceiveDrop(v, row)
		}
		b = append(b, held{row, def})
		s.bags[c.ObjectID] = b
	} else {
		b[i].InterludeItem = row
	}
	out := v.appendPickup(nil, c.ObjectID)
	if v.item == 57 {
		switch {
		case i >= 0:
			out = append(out, packet{0x64}.ints(52, 1, 1, v.count))
		case v.count > 1:
			out = append(out, packet{0x64}.ints(29, 2, 3, 57, 1, v.count))
		default:
			out = append(out, packet{0x64}.ints(30, 1, 3, 57))
		}
	}
	out = append(out, b.list(0), s.info())
	if v.item == 6353 && i < 0 && s.base().level < 6 {
		s.question = 5
		out = append(out, s.voice("013"), questSound(), packet{0xa1}.ints(5))
	}
	return s.send(out...)
}
