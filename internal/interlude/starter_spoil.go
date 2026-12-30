package interlude

import (
	"context"
	"errors"
	"l2solo/internal/storage"
	"math"
	"math/rand/v2"
	"time"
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
func (s *play) sweep(n *npc, now time.Time) error {
	n.mu.Lock()
	claim := n.spoil
	r := s.actor.roster()
	if n.hp != 0 || n.resolving || claim == nil || claim.owner != s.selected.ObjectID && !r.contains(claim.owner) || claim.busy || n.revive.IsZero() || !now.Before(n.revive) {
		n.mu.Unlock()
		return s.send(packet{37})
	}
	token := n.corpseToken
	claim.busy = true
	center := n.location()
	n.mu.Unlock()
	defer func() { n.mu.Lock(); claim.busy = false; n.mu.Unlock() }()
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
	if slots > 100 || weight > int64(s.base().maxLoad) {
		return s.send(packet{37})
	}
	if r != nil {
		err := s.distributeLoot(r, claim.loot, center, true, nil, token)
		if err == errRefused {
			return s.send(packet{37})
		}
		if err != nil && (token != "" || !errors.Is(err, errPartyCommit)) {
			return err
		}
		n.mu.Lock()
		if n.spoil == claim {
			n.spoil = nil
		}
		n.mu.Unlock()
		if err != nil {
			return err
		}
		return s.syncPartyLoot()
	}
	err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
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
		return nil
	})
	// exchange may report a bag refresh failure after a successful commit.
	// Never make an ambiguous claim payable twice.
	n.mu.Lock()
	if n.spoil == claim && (err == nil || token == "" && err != errRefused) {
		n.spoil = nil
	}
	n.mu.Unlock()
	return s.exchangeResult(err)
}
func (s *play) spoilImpact(h impact, now time.Time) error {
	w, n := h.spell, h.target
	if n != s.visible[s.target] || s.health <= 0 || s.mp < w.cost || distance3(position(s.selected), n.location()) > float64(w.escape)+s.base().radius[s.selected.Sex] || s.game.geo == nil || !s.game.geo.canSeeTarget(position(s.selected), n.location()) {
		return s.send(packet{37})
	}
	s.mp -= w.cost
	if err := s.send(packet{0x76}.ints(s.selected.ObjectID, w.id, w.rank, 1, n.id), s.mana()); err != nil {
		return err
	}
	if w.id == 42 {
		return s.sweep(n, now)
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
