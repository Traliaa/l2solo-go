package interlude

import (
	"context"
	"database/sql"
	"errors"
	"math"

	"l2solo/internal/storage"
)

func (s *play) darkRepeatTalk(n *npc, q *darkRepeatQuest, action string) error {
	if n == nil || n.data.ID != q.npc || n != s.serviceNPC() || n != s.pageSource ||
		!hasBypass(s.page, "Script "+q.name+" "+action) && !(action == "talk" && hasBypass(s.page, "Script")) {
		return s.send(packet{37})
	}
	x, err := s.darkRepeatChange(q, action, 0, 0)
	if err != nil {
		return s.exchangeResult(err)
	}
	return s.showPage(n, q.pages[x.page])
}

// All seven Java scripts read the killer's own QuestState. No party roll
// and no dependence on the recipient of the ordinary loot.
func (s *play) darkRepeatKill(mob int32) error {
	for _, q := range s.game.darkRepeat {
		if s.journal[q.id] != 1 || q.chances[mob] == 0 {
			continue
		}
		item, count := q.drop(mob, s.pathRoll)
		if count == 0 {
			continue
		}
		if _, err := s.darkRepeatChange(q, "kill", item, count); err != nil && !errors.Is(err, errRefused) {
			return err
		}
	}
	return nil
}

// For repeatable quests a zero journal stage is not proof of no award.
// Preserve the one-time character flag across exit and reacceptance.
func darkShotsReceived(r storage.InterludeQuest) bool {
	return noviceShotQuest(r.QuestID) && (r.Stage == -1 || r.QuestID == 265 && r.PathCounter == 1)
}

func (s *play) darkRepeatChange(q *darkRepeatQuest, action string, item, count int32) (darkRepeatStep, error) {
	var x darkRepeatStep
	if !s.ownsCharacter() {
		return x, errRefused
	}
	id := s.actor.id
	previous := s.journal[q.id]
	err := s.exchangeTx(func(ctx context.Context, db *storage.Queries, tx *sql.Tx) error {
		c, err := db.LockQuestActor(ctx, storage.LockQuestActorParams{OwnerName: s.user, ObjectID: id})
		if err != nil {
			return err
		}
		t, ok := s.game.classes[c.ClassID]
		if !ok || c.ClassID != s.selected.ClassID {
			return errRefused
		}
		x.level, x.race, x.class = t.atXP(c.Xp).level, t.race, c.ClassID
		if s.activeSlot > 0 {
			x.race = s.game.classes[s.baseClass].race
		}
		rows, err := db.CharacterQuests(ctx, storage.CharacterQuestsParams{OwnerName: s.user, ObjectID: id})
		if err != nil {
			return err
		}
		for _, r := range rows {
			if r.QuestID == q.id {
				x.stage = r.Stage
			}
			if darkShotsReceived(r) {
				x.shotsTaken = true
			}
		}
		if x.stage != previous || !q.valid(x.stage) {
			return errRefused
		}
		stock, err := db.LockMarketBag(ctx, id)
		if err != nil {
			return err
		}
		for _, v := range stock {
			if v.EquippedSlot >= 0 {
				continue
			}
			if v.ItemID == q.item {
				if v.Quantity <= 0 || x.first > math.MaxInt32-v.Quantity {
					return errRefused
				}
				x.first += v.Quantity
			} else if v.ItemID == q.second {
				if v.Quantity <= 0 || x.second > math.MaxInt32-v.Quantity {
					return errRefused
				}
				x.second += v.Quantity
			}
		}
		if action == "kill" {
			if err := x.collect(q, item, count); err != nil {
				return err
			}
		} else if err := x.resolve(q, action, s.pathRoll); err != nil {
			return err
		}
		if x.stage != previous {
			var changed int64
			if previous == 0 {
				changed, err = db.BeginCharacterQuest(ctx, storage.BeginCharacterQuestParams{OwnerName: s.user, ObjectID: id, QuestID: q.id})
			} else {
				changed, err = db.AdvanceCharacterQuest(ctx, storage.AdvanceCharacterQuestParams{OwnerName: s.user, ObjectID: id, QuestID: q.id, PreviousStage: previous, NextStage: x.stage})
			}
			if err != nil {
				return err
			}
			if changed != 1 {
				return errRefused
			}
		}
		if x.gains[5789] > 0 || x.gains[5790] > 0 {
			result, err := tx.ExecContext(ctx, "UPDATE interlude_quests SET path_counter=1 WHERE character_id=$1 AND quest_id=265 AND stage=1 AND path_counter=0", id)
			if err != nil {
				return err
			}
			n, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if n != 1 {
				return errRefused
			}
		}
		return s.darkRepeatInventory(ctx, db, q, stock, x)
	})
	if err != nil {
		return x, err
	}
	if previous == x.stage && len(x.gains) == 0 && !x.clear {
		return x, nil
	}
	s.journal[q.id] = x.stage
	out := []packet{s.bag().list(0), s.journal.list(), s.info()}
	sound := ""
	switch {
	case action == "abort":
		s.page = ""
	case previous == 0:
		sound = "accept"
	case x.stage == 0:
		sound = "finish"
	case x.stage == 2:
		sound = "middle"
	case action == "kill":
		sound = "itemget"
	}
	if x.gains[43] > 0 {
		out = append(out, packet{0x98}.ints(0).text("ItemSound.quest_jackpot").zero(24))
	}
	for _, shot := range []int32{5789, 5790} {
		if x.gains[shot] > 0 {
			out = append(out, packet{0xa1}.ints(26), s.shotVoice(gift{id: shot}))
		}
	}
	if sound != "" {
		out = append(out, packet{0x98}.ints(0).text("ItemSound.quest_"+sound).zero(24))
	}
	return x, s.send(out...)
}

func (s *play) darkRepeatInventory(ctx context.Context, db *storage.Queries, q *darkRepeatQuest, stock []storage.InterludeItem, x darkRepeatStep) error {
	slots := len(stock)
	existing := map[int32]int64{}
	for _, v := range stock {
		if v.EquippedSlot >= 0 {
			continue
		}
		if x.clear && (v.ItemID == q.item || v.ItemID == q.second) {
			if err := s.spend(ctx, db, &held{InterludeItem: v}, v.Quantity); err != nil {
				return err
			}
			slots--
		} else {
			existing[v.ItemID] += int64(v.Quantity)
		}
	}
	for id, amount := range x.gains {
		if !s.game.defs[id].stackable || existing[id] == 0 {
			slots++
		} else if existing[id]+int64(amount) > math.MaxInt32 {
			return errRefused
		}
	}
	if slots > len(stock) {
		if err := s.actor.checkQuestSlots(ctx, db, slots); err != nil {
			return err
		}
	}
	for id, amount := range x.gains {
		if err := s.give(ctx, db, id, amount); err != nil {
			return err
		}
	}
	return nil
}

// A single zombie or skeleton kill can credit the killer's repeatable quest
// and a separate party recipient for 103. Refusal of one does not cancel the other.
func (s *play) darkQuestKill(n *npc) error {
	if err := s.darkRepeatKill(n.data.ID); err != nil {
		return err
	}
	if err := s.darkKill(n); !errors.Is(err, errRefused) {
		return err
	}
	return nil
}
