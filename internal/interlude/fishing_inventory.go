// CT0 Fisherman, FishShots, Fishing.doDie and RestorationRandom. See NOTICE.
package interlude

import (
	"context"
	"time"

	"l2solo/internal/storage"
)

func (s *play) fishLessons() []skillLearn {
	t := s.base()
	known := map[int32]int32{}
	for _, d := range t.skills {
		known[d.ID] = d.DisplayLevel
	}
	var list []skillLearn
	for _, v := range s.anglingData().skills {
		if v.Required <= t.level && v.Level == known[v.ID]+1 {
			list = append(list, v)
		}
	}
	return list
}

func (s *play) fishTraining(n *npc) error {
	list := s.fishLessons()
	msg := packet{0x8a}.ints(1, int32(len(list)))
	for _, v := range list {
		msg = msg.ints(v.ID, v.Level, v.Level, v.Cost, 1)
	}
	s.trainer = n.id
	return s.send(msg)
}

func (s *play) fishingGear() (*held, *held) {
	f := s.anglingData()
	if f == nil {
		return nil, nil
	}
	b := s.bag()
	var rod, lure *held
	for i := range b {
		v := &b[i]
		if v.EquippedSlot == 7 && f.rods[v.ItemID].ID != 0 {
			rod = v
		}
		if v.EquippedSlot == 8 && v.def.lure && v.Quantity > 0 {
			lure = v
		}
	}
	return rod, lure
}

func (s *play) fishShot(v *held) error {
	rod, _ := s.fishingGear()
	if rod != nil && rod.def.grade != v.def.grade {
		return s.send(packet{0x64}.ints(1479, 0), packet{37})
	}
	if rod == nil || s.fishCharged {
		return s.send(packet{37})
	}
	err := s.exchange(func(ctx context.Context, q *storage.Queries) error { return s.spend(ctx, q, v, 1) })
	if err != nil {
		return s.exchangeResult(err)
	}
	s.fishCharged = true
	c := s.selected
	if err := s.fishPacket(packet{0x48}.ints(c.ObjectID, c.ObjectID, v.def.shotSkill, v.def.shotLevel, 0, 0, c.PosX, c.PosY, c.PosZ, 0, c.PosX, c.PosY, c.PosZ)); err != nil {
		return err
	}
	return s.send(s.bag().list(0))
}

func (s *play) openCatch(v *held, rows []fishReward, roll float64) error {
	slots := 80
	if s.selected.ClassID == 53 {
		slots = 100
	}
	var weight int64
	for _, item := range s.bag() {
		if item.def.category != 3 {
			slots--
		}
		weight += int64(item.Quantity) * int64(item.def.weight)
	}
	if slots < 10 || weight*100 >= 80*int64(s.base().maxLoad) {
		return s.send(packet{37})
	}
	products := fishProducts(rows, roll)
	err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
		if err := s.spend(ctx, q, v, 1); err != nil {
			return err
		}
		for _, item := range products {
			if item.ID > 0 && item.Count > 0 {
				if err := s.give(ctx, q, item.ID, item.Count); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return s.exchangeResult(err)
	}
	for _, item := range products {
		if item.ID <= 0 || item.Count <= 0 {
			continue
		}
		msg := packet{0x64}.ints(30, 1, 3, item.ID)
		if item.Count > 1 {
			msg = packet{0x64}.ints(29, 2, 3, item.ID, 1, item.Count)
		}
		if err := s.send(msg); err != nil {
			return err
		}
	}
	return s.exchangeResult(nil)
}

func fishProducts(rows []fishReward, roll float64) []craftItem {
	var sum float64
	for _, row := range rows {
		sum += float64(row.Chance)
		if roll <= sum {
			return row.Items
		}
	}
	return nil
}

func (s *play) endFish(win bool, draw func(int) int, now time.Time) error {
	a := s.fishingSession
	if a == nil {
		return nil
	}
	s.fishingSession = nil
	var result byte
	var notice int32
	var length float64
	var ranked bool
	if !a.fighting {
		notice = 1452
	}
	var err error
	if win {
		result = 1
		// In 0.1.27 both outcomes are nested inside the level lookup.
		level := s.base().level
		for _, e := range s.anglingData().enemies {
			if level >= e.Min && level <= e.Max {
				if draw(100) <= e.Probability {
					s.game.spawnCatch(e.data, position(s.selected), s.actor, now)
					notice = 1655
				} else {
					err = s.exchange(func(ctx context.Context, q *storage.Queries) error {
						if s.anglingData().contest {
							length = fishLength(a.lure, draw)
							if e := updateContest(ctx, q, now, func(c *fishingContest) error { ranked = c.record(s.selected.Name, length); return nil }); e != nil {
								return e
							}
						}
						return s.give(ctx, q, a.kind.Item, 1)
					})
					if err == nil {
						notice = 1469
					} else {
						result = 0
					}
				}
				break
			}
		}
	}
	if notice != 0 {
		if e := s.send(packet{0x64}.ints(notice, 0)); e != nil {
			return e
		}
	}
	if length > 0 && err == nil {
		if e := s.send(packet{0x64}.ints(1847, 1, 0).text(fishNumber(length))); e != nil {
			return e
		}
		if ranked {
			if e := s.send(packet{0x64}.ints(1848, 0)); e != nil {
				return e
			}
		}
	}
	if sendErr := s.fishPacket(packet{0xfe}.short(0x14).ints(s.selected.ObjectID).bytes(result)); sendErr != nil {
		return sendErr
	}
	if err != nil {
		return s.exchangeResult(err)
	}
	return s.send(packet{0x64}.ints(1460, 0), s.mana(), s.bag().list(0))
}

// Use the temporary NPC id allocator, without adding a respawn or quest timer.
func (g *Game) spawnCatch(d *npcData, where point, actor *participant, now time.Time) {
	n := &npc{data: d, point: where}
	n.maxHP = int32(float64(float32(d.Stats.HP.Value)) * g.mods.conAt(d.Stats.Con))
	n.hp = n.maxHP
	g.spirits.mu.Lock()
	defer g.spirits.mu.Unlock()
	g.spirits.next++
	n.id = 0x28000000 + g.spirits.next
	if g.catches == nil {
		g.catches = map[*npc]*catchTimer{}
	}
	g.catches[n] = &catchTimer{target: actor, activate: now.Add(2 * time.Second)}
}
