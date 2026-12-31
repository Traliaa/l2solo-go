package interlude

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"time"

	"l2solo/internal/storage"
)

// Called on restoration before accepting connections, or under r.mu.
// Never hold the shared temporary spawn lock during persistence.
func (g *Game) syncTombNPCs(r *tombRoom, now time.Time) {
	r.gateUntil[1].Store(r.state.Second.GateUntil)
	for slot := 2; slot <= 5; slot++ {
		r.gateUntil[slot].Store(r.state.Late.Gates[slot])
	}
	if !now.Before(r.until) || now.UnixMilli() < r.state.Opens {
		return
	}
	w := &g.spirits
	w.mu.Lock()
	defer w.mu.Unlock()
	spawn := func(id int32, at point, heading int32) *npc {
		n := g.spawnTemporaryLocked(g.dwarves.summons[id], at, r.until)
		n.heading = heading
		n.tomb = r
		return n
	}
	if !r.state.Opened {
		if r.box == nil {
			heading := int32(32768)
			if r.hall >= 2 {
				heading = 49152
			}
			r.box = spawn(31468, tombBoxes[r.hall], heading)
		}
		return
	}
	if r.box != nil && (r.state.Second.GateUntil == 0 || r.state.Second.Round > 0 && (r.state.Late.Wave == 0 || r.state.Late.Started[r.state.Late.Wave] != 0)) {
		delete(w.live, r.box)
		r.box = nil
	}
	for i, v := range g.dwarves.firstRoom[r.hall] {
		if r.state.Dead&(1<<i) == 0 && r.mobs[i] == nil {
			r.mobs[i] = spawn(v.ID, v.at(), v.Heading)
		}
	}
	if r.state.Late.Wave != 0 {
		if r.key != nil && r.state.Late.Taken {
			delete(w.live, r.key)
			r.key = nil
		}
		g.syncLate(r, spawn)
		return
	}
	if r.state.Second.GateUntil != 0 {
		g.syncSecond(r, spawn)
		return
	}
	if r.state.Taken {
		if r.key != nil {
			delete(w.live, r.key)
			r.key = nil
		}
	} else if k := r.state.Key; k != nil && r.key == nil {
		r.key = spawn(31467, point{k[0], k[1], k[2]}, 0)
	}
}

func (e *tombEntry) roomFor(a *participant, now time.Time) *tombRoom {
	e.mu.Lock()
	defer e.mu.Unlock()
	for i, c := range e.claims {
		r := e.rooms[i]
		if r != nil && !now.Before(r.until) {
			e.rooms[i] = nil
			continue
		}
		if r != nil && c != nil && c.until.Equal(r.until) && slices.Contains(c.ids, a.id) {
			return r
		}
	}
	return nil
}

// Only the owning session changes its position and sends TeleportToLocation.
// A reconnect loads its saved position instead of replaying the old transfer.
func (r *tombRoom) arrive(g *Game, a *participant, now time.Time) (point, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !now.Before(r.until) {
		return point{}, false
	}
	at, ok := r.pending[a]
	delete(r.pending, a)
	if !r.state.Opened && r.box == nil {
		g.syncTombNPCs(r, now)
	}
	return at, ok
}
func (s *play) tickTomb(now time.Time) error {
	g := s.game
	r := g.sepulcherEntry.roomFor(s.actor, now)
	if r != nil {
		if at, ok := r.arrive(g, s.actor, now); ok {
			if err := s.stopAttack(); err != nil {
				return err
			}
			s.pending = nil
			s.pageSource = nil
			s.actor.tombMove.Lock()
			s.actor.tombMoving = false
			s.actor.tombMove.Unlock()
			return s.finishTravel(at)
		}
	}
	if err := s.tombAuras(r, now); err != nil {
		return err
	}
	if r != s.tombView && s.tombView != nil {
		if err := s.syncTombDoors(nil, now); err != nil {
			return err
		}
	}
	here := position(s.selected)
	for i, z := range g.dwarves.sepulchers {
		if !z.includes(here) {
			continue
		}
		if r != nil && i == r.hall {
			if err := s.checkBeetles(r, now); err != nil {
				return err
			}
			return s.syncTombDoors(r, now)
		}
		// Expiry also covers logging in after the last participant disconnected.
		choices := g.restart.town(here, s.base().race)
		if len(choices) == 0 {
			return errors.New("no tomb exit town")
		}
		if err := s.stopAttack(); err != nil {
			return err
		}
		s.pending = nil
		s.pageSource = nil
		return s.travelTo(choices[rand.IntN(len(choices))], 0)
	}
	return nil
}

func (r *tombRoom) transition(n *npc, now time.Time) (tombRecord, bool) {
	next := r.state
	if n == nil || n.tomb != r || !now.Before(r.until) || now.UnixMilli() < next.Opens {
		return next, false
	}
	if next.Late.Wave != 0 && !slices.Contains(r.mobs[:], n) {
		return r.lateTransition(n, now)
	}
	switch {
	case n == r.box && !next.Opened:
		next.Opened = true
	case n == r.box && next.Second.GateUntil != 0 && next.Second.Round == 0:
		next.Second.Round = 1
		next.Second.Check = now.Add(5 * time.Second).UnixMilli()
	case n == r.key && next.Second.Ready && !next.Second.Taken:
		next.Second.Taken = true
	case n == r.key && next.Key != nil && !next.Taken:
		next.Taken = true
	default:
		if slot := slices.Index(r.beetles[:], n); slot >= 0 {
			return next.beetleDeath(n, slot, now)
		}
		i := slices.Index(r.mobs[:], n)
		if !next.Opened || i < 0 || next.Dead&(1<<i) != 0 {
			return next, false
		}
		next.Dead |= 1 << i
		if n.data.ID == 18120 {
			at := n.location()
			next.Key = &[3]int32{at.x, at.y, at.z}
		}
	}
	return next, true
}

func (a *participant) receiveTombKey(ctx context.Context, q *storage.Queries) error {
	stage, err := lockTombStage(ctx, q, a, 620)
	if err != nil {
		return err
	}
	if !tombQuestOK(stage, false) {
		return errRefused
	}
	stock, err := q.LockMarketBag(ctx, a.id)
	if err != nil {
		return err
	}
	for _, v := range stock {
		if v.ItemID != 7260 {
			continue
		}
		if v.Quantity <= 0 || v.Quantity == math.MaxInt32 || v.EquippedSlot != -1 {
			return errRefused
		}
		_, err = q.AddInterludeStack(ctx, storage.AddInterludeStackParams{OwnerName: a.owner, CharacterID: a.id, ObjectID: v.ObjectID, ItemID: 7260, Amount: 1})
		return err
	}
	if err := a.checkQuestSlots(ctx, q, len(stock)+1); err != nil {
		return err
	}
	_, err = q.StoreInterludeLoot(ctx, storage.StoreInterludeLootParams{OwnerName: a.owner, ObjectID: a.id, TemplateID: 7260, Amount: 1})
	return err
}

func (s *play) tombChest(n *npc, now time.Time) error {
	if !s.ownsCharacter() || s.serviceNPC() != n {
		return s.send(packet{37})
	}
	if n.data.ID == 31452 && s.inTombWith(n, now) {
		return s.showPage(n, s.game.dwarves.ghostPages[""])
	}
	if err := s.applyTombEvent(n, now); err != nil {
		return s.exchangeResult(err)
	}
	return s.send(packet{37})
}
func (s *play) inTombWith(n *npc, now time.Time) bool {
	r := n.tomb
	if r == nil || s.actor == nil || s.game.sepulcherEntry.roomFor(s.actor, now) != r {
		return false
	}
	zone := s.game.dwarves.sepulchers[r.hall]
	return zone.includes(position(s.selected)) && zone.includes(n.location()) && !s.game.dwarves.blocksTomb(r, position(s.selected), n.location(), now)
}

func (s *play) applyTombEvent(n *npc, now time.Time) error {
	r := n.tomb
	if !s.inTombWith(n, now) {
		return errRefused
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	next, ok := r.transition(n, now)
	if !ok {
		return errRefused
	}
	key := n == r.key
	var write func(context.Context, *storage.Queries) error
	if key {
		write = s.actor.receiveTombKey
	}
	return s.persistTomb(r, next, now, write)
}

// Caller holds the hall lock. Update the inventory and the revision together.
func (s *play) persistTomb(r *tombRoom, next tombRecord, now time.Time, write func(context.Context, *storage.Queries) error) error {
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	staged := false
	_, err := s.tryExchange(ctx, func(ctx context.Context, q *storage.Queries, tx *sql.Tx) error {
		if write != nil {
			if err := write(ctx, q); err != nil {
				return err
			}
		}
		if err := r.save(ctx, tx, s.game.server.ID, next); err != nil {
			return err
		}
		staged = true
		return nil
	})
	if err != nil {
		if !staged {
			return err
		}
		ok, probe := r.committed(ctx, s.game, next)
		if probe != nil {
			return errors.Join(errKillUnknown, err, probe)
		}
		if !ok {
			return err
		}
	}
	r.state = next
	r.rev++
	s.game.syncTombNPCs(r, now)
	if write != nil {
		s.actor.lootDirty.Store(true)
	}
	return nil
}
