package interlude

import (
	"context"
	"errors"
	"fmt"
	"l2solo/internal/storage"
	"math/rand/v2"
	"strings"
	"time"
)

const trustScript = "Script Q00217_TestimonyOfTrust "
const healerChoice = "Script Q00226_TestOfTheHealer"
const healerScript = healerChoice + " "

func (s *play) trialDialog(cmd string) (bool, error) {
	n := s.serviceNPC()
	if n == nil || !s.duty.owns(s) {
		return false, nil
	}
	id := n.data.ID
	quest, prefix := int32(217), trustScript
	if healerNPC[id] != 0 {
		quest, prefix = 226, healerScript
	} else if trustNPC[id] == 0 {
		return false, nil
	}
	selected := cmd == healerChoice && id == 30327 && s.journal[226] > 0
	if cmd != "Script" && !selected && !strings.HasPrefix(cmd, prefix) {
		return false, nil
	}
	if cmd == "Script" && id != 30191 && id != 30473 && s.journal[quest] <= 0 {
		return false, nil
	}
	reject := func() (bool, error) { return true, s.send(packet{37}) }
	if s.duty.source != n || selected && (s.pageSource != n || !s.ownsCharacter()) || !hasBypass(s.page, cmd) {
		return reject()
	}
	e := trialEvent{quest: quest, npc: id, roll: rand.IntN(5), where: position(s.selected)}
	if cmd != "Script" && !selected {
		key := strings.TrimPrefix(cmd, prefix)
		head := fmt.Sprintf("%d-", id)
		if !strings.HasPrefix(key, head) || s.game.trials[key] == "" || s.game.trials[s.duty.page] != s.page {
			return reject()
		}
		e.choice = strings.TrimSuffix(strings.TrimPrefix(key, head), ".htm")
	}
	if s.journal[quest] < 0 {
		return true, s.showPage(n, s.game.stories["alreadycompleted"])
	}
	result, err := s.runTrial(e)
	if errors.Is(err, errRefused) {
		s.page = ""
		return reject()
	}
	if err != nil {
		return true, err
	}
	key := fmt.Sprintf("%d-%s.htm", id, result.page)
	s.duty.page = key
	html := s.game.trials[key]
	if html == "" {
		html = s.game.stories["noquest"]
	}
	return true, s.showPage(n, html)
}

func (s *play) runTrial(e trialEvent) (trialResult, error) {
	var r trialResult
	var gain storage.AwardInterludeRow
	var changed bool
	id := s.selected.ObjectID
	err := s.exchange(func(ctx context.Context, db *storage.Queries) error {
		c, err := db.LockQuestActor(ctx, storage.LockQuestActorParams{OwnerName: s.user, ObjectID: id})
		if err != nil {
			return err
		}
		if c.ClassID != s.selected.ClassID {
			return errRefused
		}
		rows, err := db.CharacterQuests(ctx, storage.CharacterQuestsParams{OwnerName: s.user, ObjectID: id})
		if err != nil {
			return err
		}
		var prev int32
		var started bool
		for _, row := range rows {
			if e.quest == 226 && row.QuestID == 229 {
				started = true
			}
			if row.QuestID == e.quest {
				prev, started = row.Stage, true
			}
		}
		if prev < 0 || trialCond(prev) != s.journal[e.quest] || prev > 0 && c.ClassID != 4 && (e.quest != 217 || c.ClassID != 11) {
			return errRefused
		}
		locked, err := db.LockTrialItems(ctx, id)
		if err != nil {
			return err
		}
		items := map[int32]storage.InterludeItem{}
		bag := map[int32]int32{}
		for _, x := range locked {
			if bag[x.ItemID] != 0 || x.EquippedSlot != -1 {
				return errRefused
			}
			items[x.ItemID] = x
			bag[x.ItemID] = x.Quantity
		}
		r = e.resolve(prev, c.ClassID, s.game.classes[c.ClassID].atXP(c.Xp).level, started, bag)
		if prev == r.stage && len(r.delta) == 0 {
			return nil
		}
		changed = true
		var count int64
		if prev == 0 {
			if r.stage != 1 {
				return errRefused
			}
			count, err = db.BeginCharacterQuest(ctx, storage.BeginCharacterQuestParams{OwnerName: s.user, ObjectID: id, QuestID: e.quest})
		} else {
			count, err = db.AdvanceCharacterQuest(ctx, storage.AdvanceCharacterQuestParams{OwnerName: s.user, ObjectID: id, QuestID: e.quest, PreviousStage: prev, NextStage: r.stage})
		}
		if err != nil {
			return err
		}
		if count != 1 {
			return errRefused
		}
		for item, d := range r.delta {
			if d < 0 && bag[item] < -d || d > 0 && bag[item] > 0 && item != 7562 && item != 2749 && item != 2750 && item != 2751 && item != 2756 && item != 2761 {
				return errRefused
			}
		}
		if err = s.dutyWrite(ctx, db, items, r.delta); err != nil {
			return err
		}
		if r.stage < 0 {
			gain, err = db.GrantExperience(s.questContext(ctx), storage.AwardInterludeParams{OwnerName: s.user, ObjectID: id, GainXp: r.xp, GainSp: r.sp})
		}
		return err
	})
	if err != nil {
		return r, err
	}
	if r.spawn != 0 {
		s.game.spawnTrial(r.spawn, e.where, time.Now(), !changed, s.duty.draw)
	}
	if !changed && (r.spawn == 27120 || r.spawn == 27121) {
		return r, s.send(packet{0x98}.ints(0).text("ItemSound.quest_before_battle").zero(24))
	}
	if !changed {
		return r, nil
	}
	previous := s.journal[e.quest]
	s.journal[e.quest] = trialCond(r.stage)
	if r.stage < 0 {
		s.actor.publishAward(gain)
		s.selected.Xp, s.selected.Sp = gain.Xp, gain.Sp
	}
	msgs := []packet{s.bag().list(0), s.journal.list(), s.info()}
	sound := "middle"
	switch {
	case e.abort:
		sound = ""
	case r.stage == 1:
		sound = "accept"
	case r.stage < 0:
		sound = "finish"
		m := packet{0x2d}.ints(id, 3)
		s.game.broadcast(s.actor, position(s.selected), m)
		msgs = append(msgs, m)
	case r.spawn >= 27123 && r.spawn <= 27127:
		sound = "before_battle"
	case r.delta[2813] == 1:
		sound = "itemget"
	case e.kill && e.quest == 217 && r.stage == previous && r.delta[2752]+r.delta[2753]+r.delta[2754] == 0:
		sound = "itemget"
	case e.kill && r.stage == previous:
		sound = ""
	}
	if sound != "" {
		msgs = append(msgs, packet{0x98}.ints(0).text("ItemSound.quest_"+sound).zero(24))
	}
	return r, s.send(msgs...)
}

func (s *play) trialKill(k dutyKill) error {
	quest := int32(217)
	if k.npc >= 27123 {
		quest = 226
	}
	if s.journal[quest] <= 0 {
		return nil
	}
	_, err := s.runTrial(trialEvent{quest: quest, npc: k.npc, kill: true, roll: s.duty.draw(100), where: k.where})
	if errors.Is(err, errRefused) {
		return nil
	}
	return err
}
