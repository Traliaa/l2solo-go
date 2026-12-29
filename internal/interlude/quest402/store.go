package quest402

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"l2solo/internal/storage"
)

// Level19XP comes from the active
// experience table. Only server-validated events belong at this boundary.
type Journal struct {
	Owner     string
	Character int32
	Level19XP int64
}

type EventKind uint8

const (
	Choice EventKind = iota + 1
	Conversation
	Defeat
	Abandon
)

type Event struct {
	Kind       EventKind
	NPC        int32
	Page, Roll int
}

type Snapshot struct {
	State
	Class int32
	XP    int64
	SP    int32
}

type stacks map[int32]storage.InterludeItem

func restore(stage int32, items stacks) (State, error) {
	var s State
	if stage != 0 && stage != 1 {
		return s, fmt.Errorf("unexpected quest 402 stage %d", stage)
	}
	s.started = stage == 1
	s.sword = items[Proof].Quantity == 1
	if s.started && s.sword || s.started != (items[Esquire].Quantity == 1) {
		return State{}, errors.New("inconsistent esquire mark or proof")
	}
	for i, j := range jobs {
		mark := int32(firstMark + 2*i)
		p := progress{accepted: items[mark].Quantity == 1, paid: items[int32(firstCoin+i)].Quantity == 1, trophies: int(items[mark+1].Quantity)}
		if p.accepted && p.paid || p.trophies > j.quota || p.trophies > 0 && !p.accepted || !s.started && p != (progress{}) {
			return State{}, fmt.Errorf("inconsistent assignment %d", j.npc)
		}
		s.tasks[i] = p
	}
	for id, item := range items {
		if item.EquippedSlot != -1 || item.Quantity <= 0 || s.Count(id) != int(item.Quantity) {
			return State{}, fmt.Errorf("invalid quest stack %d", id)
		}
	}
	return s, nil
}

// Lock the character before reading the journal or inventory. After waiting
// under READ COMMITTED, the next statement sees the prior commit.
func (j Journal) read(ctx context.Context, q *storage.Queries) (Snapshot, stacks, error) {
	actor, err := q.LockQuestActor(ctx, storage.LockQuestActorParams{OwnerName: j.Owner, ObjectID: j.Character})
	if err != nil {
		return Snapshot{}, nil, err
	}
	quests, err := q.CharacterQuests(ctx, storage.CharacterQuestsParams{OwnerName: j.Owner, ObjectID: j.Character})
	if err != nil {
		return Snapshot{}, nil, err
	}
	var stage int32
	for _, quest := range quests {
		if quest.QuestID == 402 {
			stage = quest.Stage
		}
	}
	rows, err := q.LockKnightQuestItems(ctx, j.Character)
	if err != nil {
		return Snapshot{}, nil, err
	}
	items := make(stacks, len(rows))
	for _, r := range rows {
		if _, ok := items[r.ItemID]; ok {
			return Snapshot{}, nil, fmt.Errorf("duplicate quest stack %d", r.ItemID)
		}
		items[r.ItemID] = r
	}
	s, err := restore(stage, items)
	if err != nil {
		return Snapshot{}, nil, err
	}
	return Snapshot{s, actor.ClassID, actor.Xp, actor.Sp}, items, nil
}

func (j Journal) Load(ctx context.Context, db *sql.DB) (Snapshot, error) {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return Snapshot{}, err
	}
	defer func() { _ = tx.Rollback() }()
	snapshot, _, err := j.read(ctx, storage.New(tx))
	return snapshot, err
}

// Apply never accepts a caller-provided item delta, reward or character level.
// False with nil error means the event was stale or did not change the quest.
func (j Journal) Apply(ctx context.Context, db *sql.DB, expected State, event Event) (bool, error) {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	q := storage.New(tx)
	saved, items, err := j.read(ctx, q)
	if err != nil {
		return false, err
	}
	canAbandon := event.Kind == Abandon && (saved.Class == 1 || saved.Class == 7)
	if saved.State != expected || saved.Class != 0 && !canAbandon {
		return false, nil
	}
	var next State
	var reward Reward
	switch event.Kind {
	case Abandon:
		if !saved.started {
			return false, nil
		}
	case Choice:
		next, reward = saved.choose(event.NPC, event.Page, j.Level19XP > 0 && saved.XP >= j.Level19XP)
	case Conversation:
		next, reward = saved.Talk(event.NPC)
	case Defeat:
		next = saved.Kill(event.NPC, event.Roll)
	default:
		return false, nil
	}
	if next == expected {
		return false, nil
	}
	var changed int64
	if !expected.started {
		changed, err = q.BeginCharacterQuest(ctx, storage.BeginCharacterQuestParams{OwnerName: j.Owner, ObjectID: j.Character, QuestID: 402})
	} else {
		// CT0 exitQuest(true,true) clears the quest. The sword prevents a restart.
		var stage int32
		if next.started {
			stage = 1
		}
		changed, err = q.AdvanceCharacterQuest(ctx, storage.AdvanceCharacterQuestParams{OwnerName: j.Owner, ObjectID: j.Character, QuestID: 402, PreviousStage: 1, NextStage: stage})
	}
	if err != nil {
		return false, err
	}
	if changed != 1 {
		return false, errors.New("stale knight quest")
	}
	for id := int32(Proof); id < firstMark+2*int32(len(jobs)); id++ {
		if err = j.writeItem(ctx, q, items[id], id, next.Count(id)); err != nil {
			return false, err
		}
	}
	if err = j.writeItem(ctx, q, items[Esquire], Esquire, next.Count(Esquire)); err != nil {
		return false, err
	}
	if reward.XP != 0 {
		_, err = q.GrantExperience(ctx, storage.AwardInterludeParams{ObjectID: j.Character, OwnerName: j.Owner, GainXp: reward.XP, GainSp: reward.SP})
		if err != nil {
			return false, fmt.Errorf("quest 402 payout: %w", err)
		}
	}
	if err = tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func (j Journal) writeItem(ctx context.Context, q *storage.Queries, old storage.InterludeItem, id int32, count int) error {
	switch {
	case int(old.Quantity) == count:
		return nil
	case old.Quantity == 0 && count == 1:
		_, err := q.StoreInterludeLoot(ctx, storage.StoreInterludeLootParams{ObjectID: j.Character, OwnerName: j.Owner, TemplateID: id, Amount: 1})
		return err
	case count == 0:
		n, err := q.RemoveStack(ctx, storage.RemoveStackParams{OwnerName: j.Owner, ObjectID: j.Character, ObjectID_2: old.ObjectID, ItemID: id, Quantity: old.Quantity})
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("stale knight stack %d", id)
		}
		return nil
	case count == int(old.Quantity)+1:
		_, err := q.AddInterludeStack(ctx, storage.AddInterludeStackParams{CharacterID: j.Character, OwnerName: j.Owner, ObjectID: old.ObjectID, ItemID: id, Amount: 1})
		return err
	default:
		return fmt.Errorf("unexpected knight item transition %d", id)
	}
}
