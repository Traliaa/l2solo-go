package interlude

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"time"
)

// A kill is durable before dispatch. Only the recipient's session updates
// its inventory, tutorial and herb effects. No ground ID is allocated yet.
type pendingLoot struct {
	drop      *pile
	recipient int32
	until     time.Time
}

func (s *play) dispatchLoot(drops []*pile) {
	if len(drops) == 0 {
		return
	}
	if s.qaPilot {
		s.qaMarkDrop(drops)
	}
	ground := &s.game.ground
	if !s.game.autoLoot || s.writes != nil {
		ground.publish(drops)
		return
	}
	until := time.Now().Add(3 * time.Second)
	ground.Lock()
	defer ground.Unlock()
	for _, v := range drops {
		id := v.owner
		if id == 0 {
			id = s.actor.id
		}
		ground.pending = append(ground.pending, pendingLoot{v, id, until})
	}
}

// Disconnects must not keep an item invisible. Time out on a real clock,
// independently of the simulated combat clock used for protection and decay.
func (g *lootStore) takePending(id int32, now time.Time) []*pile {
	g.Lock()
	defer g.Unlock()
	var mine []*pile
	keep := g.pending[:0]
	for _, p := range g.pending {
		switch {
		case !now.Before(p.until):
			p.drop.recovered = true
			g.publishLocked([]*pile{p.drop})
		case p.recipient == id:
			mine = append(mine, p.drop)
		default:
			keep = append(keep, p)
		}
	}
	clear(g.pending[len(keep):])
	g.pending = keep
	return mine
}

func (s *play) autoCollect(now time.Time) error {
	if s.actor == nil {
		return nil
	}
	g := &s.game.ground
	drops := g.takePending(s.actor.id, time.Now())
	if len(drops) == 0 {
		return nil
	}
	// Publish only unconsumed loot, including any remaining rolls if the
	// session closes. Failed inventory writes roll back the consumed token.
	defer func() { g.publish(drops) }()
	tutorial := false
	for len(drops) > 0 {
		v := drops[0]
		if s.health <= 0 || distance3(position(s.selected), v.point) > 1500 {
			g.publish(drops[:1])
			drops = drops[1:]
			continue
		}
		if effects := s.game.defs[v.item].herb; effects != nil {
			ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
			err := consumeVisible(ctx, s.game.q, v.token, v.item, v.count)
			cancel()
			if err != nil {
				return err
			}
			drops = drops[1:]
			if err = s.applyHerb(v, effects, now); err != nil {
				return err
			}
			continue
		}
		err := s.shareDrop(s.actor.roster(), map[int32]int32{v.item: v.count}, position(s.selected), false, v)
		if errors.Is(err, errPartyCommit) {
			// A lost commit reply cannot safely re-offer a potentially paid item.
			// If it rolled back, restoreVisible will recover it on world restart.
			drops = drops[1:]
			slog.Warn("automatic loot commit uncertain", "server", s.game.server.ID, "item", v.item)
			return err
		}
		if errors.Is(err, errRefused) {
			g.publish(drops[:1])
		} else if err != nil {
			return err
		} else if v.item == 6353 && s.itemObject(6353) == 0 {
			tutorial = true
		}
		drops = drops[1:]
	}
	if err := s.syncPartyLoot(); err != nil {
		return err
	}
	if tutorial && s.itemObject(6353) != 0 && s.base().level < 6 {
		s.question = 5
		return s.send(s.voice("013"), questSound(), packet{0xa1}.ints(5))
	}
	return nil
}

// A manual retry on an overflow drop must also respect the slot limit.
func (s *play) canReceivePile(v *pile) bool {
	d, ok := s.game.defs[v.item]
	if !ok || v.count <= 0 || !fitsLootWeight(s.bag(), s.base().maxLoad, d, v.count) {
		return false
	}
	if !d.stackable {
		return int(v.count) <= 100-len(s.bag())
	}
	if held := s.receivingStack(v.item); held != nil {
		return held.Quantity <= math.MaxInt32-v.count
	}
	return len(s.bag()) < 100
}

func fitsLootWeight(items bag, limit int32, d itemDef, count int32) bool {
	if d.weight <= 0 || limit <= 0 {
		return true
	}
	remaining := int64(limit) - int64(count)*int64(d.weight)
	for _, h := range items {
		if remaining < 0 {
			return false
		}
		remaining -= int64(h.Quantity) * int64(h.def.weight)
	}
	return remaining >= 0
}
