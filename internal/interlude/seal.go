// Adapted from Living Worlds CT0 0.1.27 Q00003_WillTheSealBeBroken. See NOTICE.
package interlude

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"l2solo/internal/storage"
)

const sealQuest = "Q00003_WillTheSealBeBroken"
const talloth = 30141
const sealAccept = "Script " + sealQuest + " 30141-03.htm"
const sealDetails = "Script " + sealQuest + " 30141-05.html"

var sealDrops = map[int32]int32{20031: 1081, 20041: 1082, 20046: 1082, 20048: 1083, 20052: 1083, 20057: 1083}

func (p *gamePack) loadSeal(root, dir string) error {
	path := filepath.Join(dir, sealQuest)
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	for _, file := range []string{"30141-00.htm", "30141-01.html", "30141-02.htm", "30141-03.htm", "30141-04.html", "30141-05.html", "30141-06.html"} {
		page, err := pathHTML(filepath.Join(path, file))
		if err != nil {
			return err
		}
		p.stories[file] = page
	}
	if !hasBypass(p.stories["30141-02.htm"], sealAccept) || !hasBypass(p.stories["30141-04.html"], sealDetails) {
		return errors.New("invalid quest 3 links")
	}
	for _, id := range []int32{956, 1081, 1082, 1083} {
		d, err := p.readItem(root, id)
		if err != nil {
			return err
		}
		p.defs[id] = d
	}
	wanted := map[int32]bool{}
	for id := range sealDrops {
		wanted[id] = true
	}
	if err := p.appendProfessionSpawns(root, wanted); err != nil {
		return err
	}
	wanted[talloth] = true
	for _, cell := range p.npcs {
		for _, n := range cell {
			if n.data.ID == talloth && !hasBypass(n.data.pages[0], "Script") {
				return errors.New("missing Talloth quest link")
			}
			delete(wanted, n.data.ID)
		}
	}
	if len(wanted) != 0 {
		return fmt.Errorf("missing quest 3 spawns: %v", wanted)
	}
	return nil
}

func sealTalk(stage, level, race int32, cmd string) storyStep {
	switch stage {
	case -1:
		return storyPage("alreadycompleted")
	case 0:
		if race != 2 {
			return storyPage("30141-00.htm")
		}
		if level < 16 {
			return storyPage("30141-01.html")
		}
		if cmd == sealAccept {
			return storyStep{page: "30141-03.htm", next: 1}
		}
		if cmd == "Script" {
			return storyPage("30141-02.htm")
		}
	case 1:
		if cmd == sealDetails {
			return storyPage("30141-05.html")
		}
		if cmd == "Script" {
			return storyPage("30141-04.html")
		}
	case 2:
		if cmd == "Script" {
			return storyStep{page: "30141-06.html", next: -1, give: 956, amount: 1}
		}
	}
	return storyPage("noquest")
}

// The quest row is locked before checking the three items, including when a
// second kill keeps the same stage. Never rely on another session's cached bag.
func (s *play) sealItems(ctx context.Context, q *storage.Queries, remove bool) ([3]bool, error) {
	var found [3]bool
	rows, err := q.ListInterludeItems(ctx, s.user)
	if err != nil {
		return found, err
	}
	for _, v := range rows {
		if v.CharacterID != s.selected.ObjectID || v.ItemID < 1081 || v.ItemID > 1083 {
			continue
		}
		i := v.ItemID - 1081
		if found[i] || v.Quantity != 1 || v.EquippedSlot >= 0 {
			return found, errRefused
		}
		found[i] = true
		if remove {
			if err = s.spend(ctx, q, &held{InterludeItem: v}, 1); err != nil {
				return found, err
			}
		}
	}
	return found, nil
}

func (s *play) checkSeal(ctx context.Context, q *storage.Queries, next int32) error {
	items, err := s.sealItems(ctx, q, next <= 0)
	if err != nil {
		return err
	}
	if next == -1 && items != [3]bool{true, true, true} || next == 1 && items != [3]bool{} {
		return errRefused
	}
	return nil
}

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
