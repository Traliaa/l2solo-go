package interlude

import (
	"context"
	"database/sql"
	"errors"
	"l2solo/internal/storage"
	"sync/atomic"
	"time"
)

// Only the owning session updates its journal. A new run gets a new identity
// so a delayed party kill cannot credit a cancelled and restarted quest.
type sealRun struct {
	stage int32 // immutable for multi-stage hunts
	ready atomic.Bool
	dirty atomic.Bool
}
type sealCandidate struct {
	a   *participant
	run *sealRun
}

func (s *play) sealRecipient() sealCandidate {
	return s.questRecipient(func(a *participant) *sealRun { return a.seal.Load() })
}
func (s *play) questRecipient(current func(*participant) *sealRun) sealCandidate {
	if s.actor == nil || s.selected == nil {
		return sealCandidate{}
	}
	r := s.actor.roster()
	if r == nil || len(r.members) == 0 {
		return sealCandidate{s.actor, current(s.actor)}
	}
	center := position(s.selected)
	if n := s.visible[s.target]; n != nil {
		center = n.location()
	} else if peer, ok := s.peers[s.target]; ok {
		if p := peer.actor.here.Load(); p != nil {
			center = p.point
		}
	}
	var choices []sealCandidate
	for _, a := range r.members {
		run := current(a)
		h := a.here.Load()
		if run != nil && !run.ready.Load() && a.roster() == r && h != nil && distance3(center, h.point) < 1500 {
			choices = append(choices, sealCandidate{a, run})
		}
	}
	if len(choices) == 0 {
		return sealCandidate{}
	}
	return choices[s.pathRoll(len(choices))]
}

func (s *play) sealKill(item int32) error {
	group := s.actor.roster()
	recipient := s.sealRecipient()
	a, run := recipient.a, recipient.run
	if run == nil || run.ready.Load() {
		return nil
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	owner := &play{game: s.game, user: a.owner, selected: &character{ObjectID: a.id}}
	ready := false
	err := s.commitExchange(ctx, func(ctx context.Context, q *storage.Queries, _ *sql.Tx) error {
		if _, err := q.LockQuestActor(ctx, storage.LockQuestActorParams{ObjectID: a.id, OwnerName: a.owner}); err != nil {
			return err
		}
		change := storage.AdvanceCharacterQuestParams{OwnerName: a.owner, ObjectID: a.id, QuestID: 3, PreviousStage: 1, NextStage: 1}
		count, err := q.AdvanceCharacterQuest(ctx, change)
		if err != nil {
			return err
		}
		if count != 1 || a.seal.Load() != run || a.here.Load() == nil || a != s.actor && (group == nil || a.roster() != group || s.actor.roster() != group) {
			return errRefused
		}
		stock, err := q.LockMarketBag(ctx, a.id)
		if err != nil {
			return err
		}
		var items [3]bool
		for _, v := range stock {
			if v.ItemID >= 1081 && v.ItemID <= 1083 {
				items[v.ItemID-1081] = true
			}
		}
		if err := a.checkQuestSlots(ctx, q, len(stock)+1); err != nil {
			return err
		}
		if items[item-1081] {
			return errRefused
		}
		if err = owner.give(ctx, q, item, 1); err != nil {
			return err
		}
		items[item-1081] = true
		ready = items == [3]bool{true, true, true}
		if ready {
			change.NextStage = 2
			count, err = q.AdvanceCharacterQuest(ctx, change)
			if err != nil {
				return err
			}
			if count != 1 {
				return errRefused
			}
		}
		return nil
	})
	if errors.Is(err, errRefused) {
		return nil
	}
	if err != nil {
		return err
	}
	if ready {
		run.ready.Store(true)
	}
	run.dirty.Store(true)
	a.lootDirty.Store(true)
	if a == s.actor {
		return s.syncPartyLoot()
	}
	return nil
}
func (s *play) weightedRecipient(n *npc, active func(*participant) *sealRun) sealCandidate {
	var candidates []sealCandidate
	add := func(a *participant, weight int) {
		if run := active(a); run != nil && !run.ready.Load() {
			for range weight {
				candidates = append(candidates, sealCandidate{a, run})
			}
		}
	}
	group := s.actor.roster()
	add(s.actor, 1)
	if group != nil {
		add(s.actor, 2)
		for _, a := range group.members {
			if a != s.actor && a.roster() == group {
				add(a, 1)
			}
		}
	}
	if len(candidates) == 0 {
		return sealCandidate{}
	}
	c := candidates[0]
	if group != nil {
		c = candidates[s.pathRoll(len(candidates))]
	}
	h := c.a.here.Load()
	if h == nil || distance3(h.point, n.location()) > float64(1500+c.a.questRadius+int(n.data.Radius.Value)) {
		return sealCandidate{}
	}
	return c
}
func (a *participant) checkQuestSlots(ctx context.Context, q *storage.Queries, slots int) error {
	limit := 80
	if a.questDwarf {
		limit = 100
	}
	if slots <= limit {
		return nil
	}
	gm, err := q.CharacterGM(ctx, storage.CharacterGMParams{ObjectID: a.id, OwnerName: a.owner})
	if err != nil {
		return err
	}
	if gm {
		limit = 250
	}
	if slots <= limit {
		return nil
	}
	skills, err := q.LearnedSkills(ctx, storage.LearnedSkillsParams{ObjectID: a.id, OwnerName: a.owner})
	if err != nil {
		return err
	}
	for _, v := range skills {
		if v.SkillID == 1372 && v.SkillLevel >= 1 && v.SkillLevel <= 8 {
			limit += 6 * int(v.SkillLevel)
		}
	}
	if slots > limit {
		return errRefused
	}
	return nil
}
func (x *dwarfStep) darkSlots(stock []storage.InterludeItem, defs itemDefs) int {
	slots := len(stock)
	for id, d := range x.delta {
		if d > 0 && (!defs[id].stackable || x.items[id] == 0) {
			slots++
		}
		if d < 0 {
			left := -d
			for _, v := range stock {
				if v.ItemID != id || v.EquippedSlot != -1 {
					continue
				}
				if left < v.Quantity {
					break
				}
				slots--
				left -= v.Quantity
			}
		}
	}

	return slots
}

func (a *participant) darkRun(id, stage int32) {
	switch id {
	case 3:
		if stage == 1 {
			a.seal.Store(&sealRun{stage: 1})
		} else {
			a.seal.Store(nil)
		}
	case 103:
		if stage > 0 {
			a.craftsman.Store(&sealRun{stage: stage})
		} else {
			a.craftsman.Store(nil)
		}
	}
}

var sealDrops = map[int32]int32{20031: 1081, 20041: 1082, 20046: 1082, 20048: 1083, 20052: 1083, 20057: 1083}

func (s *play) darkKill(n *npc) error {
	id := n.data.ID
	if item := sealDrops[id]; item != 0 && s.game.darkPages[3] != nil {
		return s.sealKill(item)
	}
	switch id {
	case 27022:
		return s.merkenisKill(n, s.runDwarf)
	case 20456, 20529, 20532, 20536, 20105, 20025:
		q := int32(165)
		if id == 20105 || id == 20025 {
			q = 169
		}
		if s.journal[q] == 1 || q == 169 && s.journal[q] == 2 {
			return s.runDwarf(&dwarfStep{q: q, n: id, action: "kill"})
		}
	case 20015, 20020, 20455, 20517, 20518:
		if s.game.darkPages[103] != nil {
			return s.craftsmanKill(n)
		}
	case 27070:
		if s.journal[106] == 2 && distance3(position(s.selected), n.location()) <= float64(1500+s.actor.questRadius+int(n.data.Radius.Value)) {
			return s.runDwarf(&dwarfStep{q: 106, n: id, action: "kill"})
		}
	}
	return nil
}
func darkSound(middle bool) packet {
	name := "ItemSound.quest_itemget"
	if middle {
		name = "ItemSound.quest_middle"
	}
	return packet{0x98}.ints(0).text(name).zero(24)
}
