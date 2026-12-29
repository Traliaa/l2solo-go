// CT0 0.1.27 Q00631 and FeedableBeasts, through the meat-bearing stage.
package interlude

import (
	"context"
	"l2solo/internal/storage"
	"time"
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
	return id - age + 9 + 4*(food-6643) + (age-1)%2 + 2*int32(roll(2))
}

func (s *play) feedFarm(item *held) error {
	n := s.visible[s.target]
	if n == nil || n.data.Type != "FeedableBeast" || meatChance(n.data.ID) > 0 || s.health <= 0 || item.EquippedSlot >= 0 {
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
	err := s.exchange(func(ctx context.Context, q *storage.Queries) error { return s.spend(ctx, q, item, 1) })
	n.mu.Lock()
	n.resolving = false
	var next int32
	if err == nil {
		next = farmGrowth(n.data.ID, item.ItemID, own, s.pathRoll)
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
		grown := s.spawnCareer(631, int(next), p, time.Time{})
		grown.mu.Lock()
		if grown.hate == nil {
			grown.hate = map[*participant]int64{}
		}
		grown.hate[s.actor] += 99999
		grown.mu.Unlock()
		if err := s.syncNPCs(); err != nil {
			return err
		}
	}
	return s.exchangeResult(err)
}
