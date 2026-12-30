// CT0 0.1.27 Q00631, Q00020 and FeedableBeasts. See NOTICE.
package interlude

import (
	"context"
	"time"

	"l2solo/internal/storage"
)

func meatChance(id int32) int {
	switch {
	case id >= 21460 && id <= 21467:
		return [...]int{601000, 480000, 447000, 808000, 447000, 808000, 447000, 808000}[id-21460]
	case id >= 21479 && id <= 21486:
		return [...]int{477000, 863000}[(id-21479)%2]
	case id >= 21498 && id <= 21505:
		return [...]int{509000, 920000}[(id-21498)%2]
	}
	return 0
}

func (x *dwarfStep) farmMeat() {
	if x.action == "kill" {
		if x.stage == 1 && meatChance(x.n) > 0 && x.roll(1000000) < meatChance(x.n) {
			x.swap(7546)
			if x.count(7546) >= 120 {
				x.stage = 2
			}
		}
		return
	}
	if x.n != 31537 {
		return
	}
	switch x.action {
	case "talk":
		x.page = "31537-01.htm"
		if x.stage > 0 {
			x.stage = 1
			x.page = "31537-03a.htm"
			if x.count(7546) >= 120 {
				x.stage = 2
				x.page = "31537-04.htm"
			}
		}
	case "31537-03.htm":
		if x.stage == 0 {
			if x.level < 65 {
				x.page = "31537-02.htm"
			} else {
				x.stage = 1
			}
		}
	case "0", "1", "2", "3", "4", "5":
		if x.stage == 0 {
			return
		}
		if x.count(7546) < 120 {
			x.stage = 1
			x.page = "31537-07.htm"
			return
		}
		reward := [...][2]int32{{4039, 15}, {4043, 15}, {4044, 15}, {4040, 10}, {4042, 10}, {4041, 5}}[x.action[0]-'0']
		x.delta[reward[0]] = reward[1]
		x.clear(7546)
		x.stage = 0
		x.page = "31537-06.htm"
	}
}

func farmGrowth(id, food int32, owner bool, roll func(int) int) int32 {
	if id < 21451 || id > 21497 || food != 6643 && food != 6644 {
		return 0
	}
	age := (id - 21451) % 19
	if age == 0 {
		return id + 1 + 4*(food-6643) + int32(roll(4))
	}
	if age > 8 || !owner || (age > 4) != (food == 6644) || roll(100) >= 40 {
		return 0
	}
	// Buffalo_1_Gold_2 in FeedableBeasts has 21481, not 21480.
	if id == 21472 || id == 21474 {
		return 21481 + int32(roll(2))
	}
	return id - age + 9 + 4*(food-6643) + (age-1)%2 + 2*int32(roll(2))
}

func (s *play) feedFarm(item *held) error {
	n := s.visible[s.target]
	if n == nil || !s.ownsCharacter() || item.EquippedSlot >= 0 {
		return s.send(packet{37})
	}
	// BeastSpice accepts TamedBeast (a FeedableBeast subclass), but the
	// growth script excludes it: manual spice cannot renew or grant a jewel.
	trained := n.data.farm != nil
	if !trained && (n.data.Type != "FeedableBeast" || n.data.ID < 21451 || n.data.ID > 21505 || (n.data.ID-21451)%19 > 16) {
		return s.send(packet{37})
	}
	at, p := position(s.selected), n.location()
	if distance3(at, p) > 40 || !s.game.geo.canSeeTarget(at, p) {
		return s.send(packet{37})
	}
	now := time.Now()
	own := s.careerOwns(n, 631, now)
	n.mu.Lock()
	if n.hp <= 0 || n.resolving {
		n.mu.Unlock()
		return s.send(packet{37})
	}
	n.resolving = true
	n.mu.Unlock()
	next := farmGrowth(n.data.ID, item.ItemID, own, s.pathRoll)
	if meatChance(n.data.ID) > 0 {
		next = farmAdult(n.data.ID, item.ItemID, own, s.selected.ClassID, s.pathRoll)
	}
	jewel := tamedFarm(next) && s.journal[20] == 1 && s.pathRoll(100) < 5 && s.count(jewelOfInnocence) == 0
	err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
		if jewel {
			id := s.actor.id
			if _, err := q.LockQuestActor(ctx, storage.LockQuestActorParams{OwnerName: s.user, ObjectID: id}); err != nil {
				return err
			}
			stock, err := q.LockDwarfStock(ctx, id)
			if err != nil {
				return err
			}
			for _, v := range stock {
				if v.ItemID == jewelOfInnocence {
					return errRefused
				}
			}
			changed, err := q.AdvanceCharacterQuest(ctx, storage.AdvanceCharacterQuestParams{OwnerName: s.user, ObjectID: id, QuestID: 20, PreviousStage: 1, NextStage: 2})
			if err != nil {
				return err
			}
			if changed != 1 {
				return errRefused
			}
		}
		if err := s.spend(ctx, q, item, 1); err != nil {
			return err
		}
		if jewel {
			return s.give(ctx, q, jewelOfInnocence, 1)
		}
		return nil
	})
	n.mu.Lock()
	n.resolving = false
	if err != nil {
		n.mu.Unlock()
		return s.exchangeResult(err)
	}
	if next != 0 {
		n.hp = 0
		if n.respawn > 0 {
			n.revive = now.Add(n.respawn)
		}
	}
	n.mu.Unlock()
	if next != 0 {
		if own {
			s.removeCareerNPC(n)
		}
		s.spawnFarm(next, p, now)
		if err := s.syncNPCs(); err != nil {
			return err
		}
	}
	if jewel {
		s.journal[20] = 2
		if err := s.send(s.journal.list()); err != nil {
			return err
		}
	}
	return s.exchangeResult(nil)
}

func tamedFarm(id int32) bool { return id >= 16013 && id <= 16018 }

func farmAdult(id, food int32, owner bool, class int32, roll func(int) int) int32 {
	if !owner || meatChance(id) == 0 {
		return 0
	}
	species, variant := (id-21451)/19, (id-21451)%19-9
	if food != 6643+variant/4 || roll(100) >= 25 {
		return 0
	}
	if roll(2) == 0 {
		tame := [...]int32{16017, 16013, 16015}[species]
		if class >= 10 && class <= 17 || class >= 25 && class <= 30 ||
			class >= 38 && class <= 43 || class >= 49 && class <= 52 ||
			class >= 94 && class <= 98 || class >= 103 && class <= 105 ||
			class >= 110 && class <= 112 || class == 115 || class == 116 {
			tame++
		}
		return tame
	}
	if roll(5) == 0 {
		return 21824 + 2*species + variant%2
	}
	return 21468 + 19*species + variant%2
}

func (s *play) spawnFarm(id int32, p point, now time.Time) {
	if tamedFarm(id) {
		s.trainBeast(id, p, now)
		return
	}
	grown := s.spawnCareer(631, int(id), p, time.Time{})
	grown.mu.Lock()
	if grown.hate == nil {
		grown.hate = map[*participant]int64{}
	}
	grown.hate[s.actor] += 99999
	grown.mu.Unlock()
	if id >= 21824 && id <= 21829 {
		if s.career.farmMorph == nil {
			s.career.farmMorph = map[*npc]time.Time{}
		}
		s.career.farmMorph[grown] = now.Add(10 * time.Second)
	}
}

func (s *play) tickFarm(now time.Time) error {
	if err := s.tickTrained(now); err != nil {
		return err
	}
	changed := false
	for n, due := range s.career.farmMorph {
		if now.Before(due) {
			continue
		}
		n.mu.Lock()
		if n.resolving {
			n.mu.Unlock()
			continue
		}
		alive := n.hp > 0
		n.hp = 0
		n.mu.Unlock()
		s.removeCareerNPC(n)
		if alive {
			k := n.data.ID - 21824
			s.spawnFarm(21468+19*(k/2)+k%2, n.location(), now)
		}
		changed = true
	}
	if changed {
		return s.syncNPCs()
	}
	return nil
}
