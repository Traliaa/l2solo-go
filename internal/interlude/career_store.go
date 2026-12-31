package interlude

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"time"

	pr "l2solo/internal/interlude/profession"
	"l2solo/internal/interlude/profession/professiondb"
	"l2solo/internal/storage"
)

func band(id int) string {
	switch {
	case id >= 211 && id <= 216:
		return "secondClassChange35"
	case id >= 217 && id <= 221:
		return "secondClassChange37"
	case id >= 222 && id <= 233:
		return "secondClassChange39"
	}
	return ""
}
func (s *play) resumeCareer(ctx context.Context) error {
	s.career = nil
	if s.game.careers == nil {
		return s.resumeDuty(ctx)
	}
	s.duty = nil
	c := &career{vars: map[int]map[string]int{}, paid: map[string]bool{}, worlds: map[int]map[string]any{}, dialogs: map[int]pr.Dialog{}, timers: map[careerTimer]careerDeadline{}, objects: map[*npc]int{}, flags: map[*npc]int{}}
	for id := range s.game.careers.scripts {
		s.journal[id] = 0
	}
	ctx, stop := context.WithTimeout(ctx, 3*time.Second)
	defer stop()
	rows, err := s.game.q.CharacterQuests(ctx, storage.CharacterQuestsParams{OwnerName: s.user, ObjectID: s.selected.ObjectID})
	if err != nil {
		return err
	}
	for _, r := range rows {
		id := int(r.QuestID)
		if b := band(id); b != "" {
			c.paid[b] = true
		}
		if s.game.careers.scripts[id] == "" {
			continue
		}
		// Legacy Test of the Healer packs cond=6 and gupu=1 into stage 106.
		// Leave the stored value untouched until the next successful transition.
		if id == 226 && r.Stage == declinedGupu {
			s.journal[id] = trialCond(r.Stage)
			c.vars[id] = map[string]int{"gupu": 1}
			continue
		}
		if r.Stage > 100 {
			return fmt.Errorf("incompatible legacy profession stage %d/%d", id, r.Stage)
		}
		s.journal[id] = r.Stage
	}
	vars, err := professiondb.New(s.game.db).ReadVars(ctx, s.selected.ObjectID)
	if err != nil {
		return err
	}
	for _, v := range vars {
		var m map[string]int
		if err = json.Unmarshal(v.Data, &m); err != nil {
			return err
		}
		c.vars[int(v.QuestID)] = m
	}
	s.career = c
	return nil
}
func (s *play) progress(id int) pr.Progress {
	p := pr.Progress{Stage: int(s.journal[id]), Vars: s.career.vars[id], Diamonds: s.career.paid, Bag: map[int]int{}}
	for _, x := range s.bag() {
		p.Bag[int(x.ItemID)] += int(x.Quantity)
	}
	return p
}

func careerChanged(before pr.Progress, after pr.Transition, promote int) bool {
	return after.Foul != nil || before.Stage != after.Stage ||
		!maps.Equal(before.Bag, after.Bag) || !maps.Equal(before.Vars, after.Vars) ||
		!maps.Equal(before.Diamonds, after.Diamonds) || after.XP != 0 || after.SP != 0 || promote != 0
}
func (s *play) saveCareer(id int, before pr.Progress, after pr.Transition, promote int) error {
	if !careerChanged(before, after, promote) {
		return nil
	}
	if err := s.persistCareer(id, before, after, promote); err != nil {
		return err
	}
	return s.notifyCareer()
}

// Lock the character before inspecting the quest, inventory and counters.
// A second session cannot commit a stale same-stage kill or repeat a reward.
func (s *play) persistCareer(id int, before pr.Progress, after pr.Transition, promote int) error {
	if !s.ownsSessionCharacter() {
		return errRefused
	}
	return s.persistCareerEvent(id, before, after, promote, nil, s.base().level)
}

func (s *play) persistCareerEvent(id int, before pr.Progress, after pr.Transition, promote int, credit *trialKill, level int32) error {
	if credit != nil && !credit.permits(s, id, before, after, promote) {
		return errRefused
	}
	// A death callback may only update quest variables for the same
	// character. Ordinary exchanges still require a living actor.
	loss := id == 230 && s.health == 0 && before.Stage > 0 && after.Stage == before.Stage &&
		after.XP == 0 && after.SP == 0 && promote == 0 && maps.Equal(before.Bag, after.Bag) && maps.Equal(before.Diamonds, after.Diamonds) &&
		s.inside && s.selected != nil && s.actor != nil && s.actor.id == s.selected.ObjectID &&
		s.actor.owner == s.user && s.selected.OwnerName == s.user && s.career != nil &&
		s.career.worlds[230]["deathListener"] == int(s.selected.ObjectID)
	if before.Stage < 0 || (!s.ownsCharacter() && !loss && credit == nil) {
		return errRefused
	}
	var gain storage.AwardInterludeRow
	cid := s.selected.ObjectID
	err := s.exchangeTx(func(ctx context.Context, q *storage.Queries, tx *sql.Tx) error {
		actor, err := q.LockQuestActor(ctx, storage.LockQuestActorParams{ObjectID: cid, OwnerName: s.user})
		if err != nil {
			return err
		}
		if actor.ClassID != s.selected.ClassID || s.game.classes[actor.ClassID].atXP(actor.Xp).level != level {
			return errRefused
		}
		rows, err := q.CharacterQuests(ctx, storage.CharacterQuestsParams{ObjectID: cid, OwnerName: s.user})
		if err != nil {
			return err
		}
		stage := 0
		for _, row := range rows {
			if int(row.QuestID) == id {
				stage = int(row.Stage)
			}
			if b := band(int(row.QuestID)); b != "" && after.Diamonds[b] && !before.Diamonds[b] {
				return errRefused
			}
		}
		legacyGupu := id == 226 && stage == declinedGupu
		if !legacyGupu && stage != before.Stage || legacyGupu && before.Stage != int(trialCond(declinedGupu)) {
			return errRefused
		}
		vq := professiondb.New(tx)
		saved, err := vq.ReadVars(ctx, cid)
		if err != nil {
			return err
		}
		var old map[string]int
		for _, row := range saved {
			if int(row.QuestID) == id {
				if err = json.Unmarshal(row.Data, &old); err != nil {
					return err
				}
			}
		}
		persisted := old
		if legacyGupu && old == nil {
			old = map[string]int{"gupu": 1}
		}
		if !maps.Equal(old, before.Vars) {
			return errRefused
		}
		if after.Foul != nil {
			if id != 230 || after.Foul.Owner == int(cid) {
				return errRefused
			}
			if err = s.game.duels.saveFoul(ctx, q, vq, after.Foul); err != nil {
				return err
			}
		}
		list, err := q.ListInterludeItems(ctx, s.user)
		if err != nil {
			return err
		}
		actual := map[int]int{}
		var hand int32
		for _, x := range list {
			if x.CharacterID == cid {
				actual[int(x.ItemID)] += int(x.Quantity)
				if x.EquippedSlot == 7 {
					hand = x.ItemID
				}
			}
		}
		// Totals alone cannot distinguish the required weapon in the bag
		// from one equipped at callback time. Zeruel uses the attack instead.
		if credit != nil && (id == 212 && credit.mob == 27119 || id == 218 && credit.mob == 27077) && hand != s.dutyHand() {
			return errRefused
		}
		if !maps.Equal(actual, before.Bag) {
			return errRefused
		}
		if stage == 0 {
			if after.Stage <= 0 {
				return errRefused
			}
			n, err := q.BeginCharacterQuest(ctx, storage.BeginCharacterQuestParams{ObjectID: cid, OwnerName: s.user, QuestID: int32(id)})
			if err != nil {
				return err
			}
			if n != 1 {
				return errRefused
			}
			stage = 1
		}
		if stage != after.Stage {
			n, err := q.AdvanceCharacterQuest(ctx, storage.AdvanceCharacterQuestParams{ObjectID: cid, OwnerName: s.user, QuestID: int32(id), PreviousStage: int32(stage), NextStage: int32(after.Stage)})
			if err != nil {
				return err
			}
			if n != 1 {
				return errRefused
			}
		}
		if !maps.Equal(persisted, after.Vars) {
			m := after.Vars
			if m == nil {
				m = map[string]int{}
			}
			raw, err := json.Marshal(m)
			if err != nil {
				return err
			}
			if err = vq.WriteVars(ctx, professiondb.WriteVarsParams{CharacterID: cid, QuestID: int32(id), Data: raw}); err != nil {
				return err
			}
		}
		for item, qty := range actual {
			remove := qty - after.Bag[item]
			if remove <= 0 {
				continue
			}
			for _, x := range s.bag() {
				if int(x.ItemID) != item || remove == 0 {
					continue
				}
				if x.EquippedSlot >= 0 {
					if x.EquippedSlot != 7 || item < 3026 || item > 3029 {
						return errRefused
					}
					n, err := q.ClearInterludeSlot(ctx, storage.ClearInterludeSlotParams{OwnerName: s.user, CharacterID: cid, EquippedSlot: 7})
					if err != nil {
						return err
					}
					if n != 1 {
						return errRefused
					}
					x.EquippedSlot = -1
				}
				amount := min(int(x.Quantity), remove)
				if err = s.spend(ctx, q, &x, int32(amount)); err != nil {
					return err
				}
				remove -= amount
			}
			if remove != 0 {
				return errRefused
			}
		}
		for item, qty := range after.Bag {
			add := qty - actual[item]
			if add <= 0 {
				continue
			}
			if add > math.MaxInt32 {
				return errRefused
			}
			if err = s.give(ctx, q, int32(item), int32(add)); err != nil {
				return fmt.Errorf("quest %d item %d: %w", id, item, err)
			}
		}
		if promote != 0 {
			saga := s.game.careers.sagas[id]
			if saga.To != promote || saga.From != int(actor.ClassID) || after.Stage != -1 {
				return errRefused
			}
			n, err := q.PromoteFighter(ctx, storage.PromoteFighterParams{ObjectID: cid, OwnerName: s.user, PreviousClass: actor.ClassID, NextClass: int32(promote), MinXp: s.game.experience.ToLevel[76]})
			if err != nil {
				return err
			}
			if n != 1 {
				return errRefused
			}
		}
		if after.XP != 0 || after.SP != 0 {
			gain, err = q.AwardInterlude(ctx, storage.AwardInterludeParams{ObjectID: cid, OwnerName: s.user, GainXp: int64(after.XP), GainSp: int32(after.SP)})
		}
		return err
	})
	if err != nil {
		return err
	}
	if before.Stage != after.Stage {
		s.cancelTrialKills(id)
	}
	s.journal[id] = int32(after.Stage)
	s.career.vars[id] = after.Vars
	s.career.paid = after.Diamonds
	if promote != 0 {
		s.selected.ClassID = int32(promote)
		s.game.mu.Lock()
		s.actor.profession = int32(promote)
		s.game.mu.Unlock()
	}
	if after.XP != 0 || after.SP != 0 {
		s.actor.publishAward(gain)
		s.selected.Xp, s.selected.Sp = gain.Xp, gain.Sp
	}
	return nil
}
func (s *play) notifyCareer() error {
	return s.send(s.journal.list(), s.bag().list(0), s.info(), s.base().skillList())
}

// Abort removes the items registered by this script only. AbstractSagaQuest
// expressly excludes the Ice Crystal and the Divine Stone of Wisdom.
func (s *play) abandonCareer(id int) error {
	if !s.ownsCharacter() || s.health <= 0 || s.journal[id] <= 0 {
		return s.send(packet{37})
	}
	if id == 230 {
		s.game.duels.mu.Lock()
		s.game.duels.syncOwner(s)
	}
	p := s.progress(id)
	next := pr.Progress{Bag: maps.Clone(p.Bag), Diamonds: p.Diamonds}
	if q := s.game.careers.rules[id]; q != nil {
		for _, item := range q.RegisterQuestItems {
			delete(next.Bag, item)
		}
	} else {
		for i, item := range s.game.careers.sagas[id].Item {
			if i != 0 && i != 2 {
				delete(next.Bag, item)
			}
		}
	}
	err := s.persistCareer(id, p, pr.Transition{Progress: next}, 0)
	if err == nil {
		s.clearCareer(id)
	}
	if id == 230 {
		s.game.duels.mu.Unlock()
	}
	if err != nil {
		return err
	}
	s.page = ""
	return s.notifyCareer()
}
