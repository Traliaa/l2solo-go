package interlude

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"l2solo/internal/storage"
)

// Membership is persisted for offline players too. Do not replace an
// independent completed quest or a leader's progress in a different run.
func (p *clanTrial) shareAmbition(ctx context.Context, tx *sql.Tx) (retErr error) {
	if !p.chief() {
		return errRefused
	}
	var rows *sql.Rows
	var err error
	if p.shareClan {
		rows, err = tx.QueryContext(ctx, `WITH enrolled AS (
 INSERT INTO interlude_quests(character_id,quest_id,stage)
 SELECT member,503,1 FROM interlude_members WHERE clan=$1 AND member<>$1 ORDER BY member
 ON CONFLICT(character_id,quest_id) DO UPDATE SET stage=1 WHERE interlude_quests.stage=0
 RETURNING character_id,quest_id)
 INSERT INTO interlude_profession_vars(character_id,quest_id,data)
 SELECT character_id,quest_id,jsonb_build_object('Leader',$1::integer,'Run',$2::bigint) FROM enrolled
 ON CONFLICT(character_id,quest_id) DO UPDATE SET data=excluded.data RETURNING character_id`, p.self, p.vars.Run)
	} else {
		rows, err = tx.QueryContext(ctx, `UPDATE interlude_quests q SET stage=0 FROM interlude_profession_vars v
 WHERE v.character_id=q.character_id AND v.quest_id=q.quest_id AND q.quest_id=503 AND q.stage=1
 AND v.data @> jsonb_build_object('Leader',$1::integer,'Run',$2::bigint) RETURNING q.character_id`, p.self, p.closingRun)
	}
	if err != nil {
		return err
	}
	defer func() { retErr = errors.Join(retErr, rows.Close()) }()
	p.notify = make(map[int32]bool)
	for rows.Next() {
		var id int32
		if err = rows.Scan(&id); err != nil {
			return err
		}
		p.notify[id] = true
	}
	return rows.Err()
}
func (s *play) syncAmbition() error {
	if s.actor == nil || !s.actor.ambitionDirty.Swap(false) {
		return nil
	}
	ctx, cancel := context.WithTimeout(s.ctx, 2*time.Second)
	defer cancel()
	var stage int32
	err := s.game.db.QueryRowContext(ctx, "SELECT stage FROM interlude_quests WHERE character_id=$1 AND quest_id=503", s.actor.id).Scan(&stage)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		s.actor.ambitionDirty.Store(true)
		return err
	}
	s.journal[503] = stage
	return s.send(s.journal.list())
}
func (s *play) ambitionEvents(n *npc, p *clanTrial) {
	if p.shareClan || p.closeClan {
		s.game.mu.Lock()
		for a := range s.game.chat {
			if p.notify[a.id] {
				a.ambitionDirty.Store(true)
			}
		}
		s.game.mu.Unlock()
	}
	if p.wyrms {
		for range 2 {
			s.trialSpawn(27178, n.location(), time.Time{})
		}
	}
	if p.sisters {
		end := p.now.Add(3 * time.Minute)
		s.trialSay(n, "Blood and honor!")
		s.trialSay(s.trialSpawn(30759, point{160665, 21209, -3710}, end), "Ambition and power!")
		s.trialSay(s.trialSpawn(30758, point{160665, 21291, -3710}, end), "War and death!")
	}
}

type ambitionRule struct{ stage, item, limit, chance int32 }

var ambitionDrops = map[int32]ambitionRule{
	20282: {2, 3842, 10, 200000}, 20243: {2, 3842, 10, 150000}, 20137: {2, 3841, 10, 200000}, 20285: {2, 3841, 10, 250000}, 27178: {2, 3840, 10, 1000000},
	20654: {5, 3844, 10, 250000}, 20656: {5, 3844, 10, 350000},
	20668: {10, 0, 0, 150000}, 27179: {10, 3847, 6, 800000}, 27181: {10, 0, 0, 0},
}

func (r ambitionRule) roll(draw func(int) int) []int32 {
	var out []int32
	if r.item != 0 && draw(1000000) < int(r.chance) {
		out = append(out, r.item)
	}
	if r.item == 3844 {
		id := int32(3846)
		if draw(4) == 0 {
			id = 3845
		}
		if draw(1000000) < int(r.chance) {
			out = append(out, id)
		}
	}
	return out
}

// CT0 lets the leader act directly. Other members need a living leader nearby.
func ambitionInRange(leader, actor *participant, n *npc) bool {
	if leader == nil || n == nil || !questInRange(leader, n) {
		return false
	}
	view := leader.view.Load()
	return leader == actor || view != nil && !view.dead
}
func (s *play) ambitionKill(n *npc, r ambitionRule) error {
	if s.actor.clan.id == 0 {
		return nil
	}
	leader := s.game.oathOnline(s.actor.clan.id)
	if !ambitionInRange(leader, s.actor, n) {
		return nil
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	var granted bool
	var spawn int32
	err := s.commitExchange(ctx, func(ctx context.Context, q *storage.Queries, tx *sql.Tx) error {
		clan, err := q.LockClan(ctx, leader.id)
		if err != nil {
			return err
		}
		if clan.Rank != 4 {
			return errRefused
		}
		if _, err = q.LockQuestActor(ctx, storage.LockQuestActorParams{ObjectID: leader.id, OwnerName: leader.owner}); err != nil {
			return err
		}
		var stage int32
		err = tx.QueryRowContext(ctx, `SELECT q.stage FROM interlude_quests q JOIN interlude_members m ON m.clan=q.character_id
 WHERE q.character_id=$1 AND q.quest_id=503 AND m.member=$2`, leader.id, s.actor.id).Scan(&stage)
		if err != nil {
			return err
		}
		if stage != r.stage || !ambitionInRange(leader, s.actor, n) {
			return errRefused
		}
		if n.data.ID == 27181 {
			spawn = 30765
			return nil
		}
		stock, err := q.LockMarketBag(ctx, leader.id)
		if err != nil {
			return err
		}
		count := map[int32]int32{}
		objects := map[int32]int32{}
		for _, v := range stock {
			count[v.ItemID] += v.Quantity
			objects[v.ItemID] = v.ObjectID
		}
		if n.data.ID == 20668 {
			// Java compares getRandom(50) with 150000, not a percent.
			if count[3847] < 6 && s.pathRoll(50) < int(r.chance) {
				spawn = 27179
			}
			return nil
		}
		slots := len(stock)
		for _, id := range r.roll(s.pathRoll) {
			if count[id] >= r.limit {
				continue
			}
			if objects[id] == 0 {
				slots++
				if err = leader.checkQuestSlots(ctx, q, slots); err != nil {
					return err
				}
				_, err = q.StoreInterludeLoot(ctx, storage.StoreInterludeLootParams{OwnerName: leader.owner, ObjectID: leader.id, TemplateID: id, Amount: 1})
			} else {
				_, err = q.AddInterludeStack(ctx, storage.AddInterludeStackParams{OwnerName: leader.owner, CharacterID: leader.id, ObjectID: objects[id], ItemID: id, Amount: 1})
			}
			if err != nil {
				return err
			}
			granted = true
		}
		return nil
	})
	if errors.Is(err, errRefused) {
		return nil
	}
	if err != nil {
		return err
	}
	switch spawn {
	case 30765:
		c := s.trialSpawn(30765, n.location(), s.commandTime().Add(3*time.Minute))
		s.trialSay(c, "Curse of the gods on the one that defiles the property of the empire!")
	case 27179:
		s.trialSpawn(spawn, position(s.selected), time.Time{})
	}
	if granted {
		leader.lootDirty.Store(true)
		if leader == s.actor {
			return s.syncPartyLoot()
		}
	}
	return nil
}
func (s *play) graveHit(n *npc, now time.Time) error {
	n.mu.Lock()
	low := n.hp > 0 && n.hp*2 < n.maxHP
	n.mu.Unlock()
	if !low {
		return nil
	}
	if s.pathRoll(100) < 4 {
		s.trialSpawn(27180, n.location(), time.Time{})
		return nil
	}
	return s.travelTo(point{185462, 20342, -3250}, 0)
}
