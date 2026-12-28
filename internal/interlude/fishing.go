// Adapted from CT0 Player, Fishing, LookingForFishTask, Pumping and Reeling.
// State belongs to the game session and advances on its existing clock.
package interlude

import (
	"math"
	"time"
)

type angling struct {
	lure                     int32
	kind                     fishKind
	rod                      fishRod
	grade                    byte
	next, deadline           time.Time
	interval                 time.Duration
	daylight, fighting, skip bool
	hp, seconds              int32
	mode, deceptive, anim    byte
}

func (s *play) anglingData() *fishingData {
	if s.game == nil || s.game.fishing == nil {
		return nil
	}
	return s.game.fishing.angling
}

func lureDelay(id int32) time.Duration {
	switch id {
	case 6519, 6522, 6525, 8505, 8508, 8511:
		return 133 * time.Millisecond
	case 6521, 6524, 6527:
		return 66 * time.Millisecond
	case 6520, 6523, 6526, 8506, 8507, 8509, 8510, 8512, 8513, 7610, 7611, 7612, 7613, 7807, 7808, 7809, 8484, 8485, 8486:
		return 100 * time.Millisecond
	}
	return 0
}

func chooseFish(id, rank int32, draw func(int) int) fishKey {
	k := fishKey{level: 1, grade: 1}
	if rank > 0 {
		r := draw(100)
		k.level = rank
		if r > 85 {
			k.level = min(27, rank+1)
		} else if r > 50 {
			k.level = max(1, rank-1)
		}
	}
	r := draw(100)
	var groups [4]int32
	a, b, c := 54, 74, 94
	switch id {
	case 7610, 7611, 7612, 7613:
		k.group = 3
		return k
	case 8484, 8485, 8486:
		a, b, c = 33, 66, 99
		switch id {
		case 8486:
			k.grade = 0
			groups = [4]int32{4, 5, 6}
		case 8485:
			k.grade = 2
			groups = [4]int32{7, 8, 9}
		default:
			groups = [4]int32{0, 1, 2}
		}
	case 7807, 7808, 7809, 8506, 8509, 8512:
		b, c = 77, 99
		k.grade = 0
		switch id {
		case 7807, 8506:
			groups = [4]int32{5, 4, 6}
		case 7808, 8509:
			groups = [4]int32{4, 6, 5}
		default:
			groups = [4]int32{6, 5, 4}
		}
		if id >= 8506 {
			k.grade = 2
			for i := range groups {
				groups[i] += 3
			}
		}
	case 6519, 6520, 6521, 8505, 8507:
		groups = [4]int32{1, 0, 2, 3}
	case 6522, 6523, 6524, 8508, 8510:
		groups = [4]int32{0, 1, 2, 3}
	case 6525, 6526, 6527, 8511, 8513:
		a = 55
		groups = [4]int32{2, 1, 0, 3}
	default:
		k.group = -1
		return k
	}
	switch {
	case r <= a:
		k.group = groups[0]
	case r <= b:
		k.group = groups[1]
	case r <= c:
		k.group = groups[2]
	default:
		k.group = groups[3]
	}
	return k
}

func (f *fishingData) bait(geo *region, from point, heading int32, distance int) (point, bool) {
	if geo == nil {
		return point{}, false
	}
	for _, z := range f.water {
		if z.covers(from) {
			return point{}, false
		}
	}
	sin, cos := math.Sincos(float64(heading) / 182.044444444 * math.Pi / 180)
	test := func(d int) (point, bool) {
		p := point{x: int32(float64(from.x) + cos*float64(d)), y: int32(float64(from.y) + sin*float64(d))}
		for _, z := range f.spots {
			if !z.contains(p.x, p.y) {
				continue
			}
			for _, w := range f.water {
				p.z = w.Max
				if !w.covers(p) {
					continue
				}
				h, ok := geo.nearest(p)
				high, ok2 := geo.nearest(point{p.x, p.y, from.z})
				return p, ok && ok2 && h.z <= p.z && high.z <= p.z && geo.canSeeTarget(from, p)
			}
			break
		}
		return point{}, false
	}
	if p, ok := test(distance); ok {
		return p, true
	}
	for d := 250; d >= 90; d-- {
		if p, ok := test(d); ok {
			return p, true
		}
	}
	return point{}, false
}

func (s *play) fishingCommand(b []byte) bool {
	switch b[0] {
	case 0xd0:
		return len(b) == 3 && le.Uint16(b[1:]) == 0x1f || len(b) == 11 && le.Uint16(b[1:]) == 5 && le.Uint32(b[3:]) >= 6535 && le.Uint32(b[3:]) <= 6540
	case 0x46, 0x0f, 0x38, 0x3f, 0x30, 0x48:
		return true
	case 0x2f:
		return len(b) == 10 && le.Uint32(b[1:]) >= 1312 && le.Uint32(b[1:]) <= 1314
	case 0x14:
		if len(b) == 9 {
			for _, v := range s.bag() {
				if uint32(v.ObjectID) == le.Uint32(b[1:]) {
					return v.def.handler == "FishShots"
				}
			}
		}
	}
	return false
}

func (s *play) fishPacket(p packet) error {
	s.game.broadcast(s.actor, position(s.selected), p)
	return s.send(p)
}

func (s *play) useFishing(d skillDefinition, now time.Time, draw func(int) int) error {
	f := s.anglingData()
	if f == nil || len(s.pending) > 0 || s.mp < d.Cost || now.Before(s.skillReuse[d.ID]) || now.Before(s.ready) {
		return s.send(packet{37})
	}
	rank, power := int32(-1), float64(1)
	for _, v := range s.base().skills {
		if v.ID == 1315 {
			rank, power = v.DisplayLevel, v.Bonus
		}
	}
	a := s.fishingSession
	if d.ID == 1312 {
		if a != nil {
			s.mp -= d.Cost
			return s.endFish(false, draw, now)
		}
		rod, lure := s.fishingGear()
		if rod == nil {
			return s.send(packet{0x64}.ints(1453, 0), packet{37})
		}
		if lure == nil || lureDelay(lure.ItemID) == 0 {
			return s.send(packet{0x64}.ints(1454, 0), packet{37})
		}
		p, ok := f.bait(s.game.geo, position(s.selected), s.selected.Heading, 90+draw(161))
		if !ok {
			return s.send(packet{0x64}.ints(1457, 0), packet{37})
		}
		id := lure.ItemID
		if h, ok := s.boosts[2274]; ok && now.Before(h.until) {
			rank = int32(h.amount)
		}
		key := chooseFish(id, rank, draw)
		list := f.fish[key]
		if len(list) == 0 {
			return s.send(packet{37})
		}
		kind := list[draw(len(list))]
		a = &angling{lure: id, kind: kind, grade: byte(key.grade), rod: f.rods[rod.ItemID], next: now.Add(10 * time.Second), deadline: now.Add(time.Duration(10+kind.Start) * time.Second), interval: time.Duration(kind.Delay) * lureDelay(id)}
		night := byte(0)
		if id == 8485 || id >= 8505 && id <= 8513 {
			night = 1
			if gameMinutes(s.game.reference, now) >= 360 {
				key.group = -1
				a.daylight = true
			}
		}
		if err := s.stopAttack(); err != nil {
			return err
		}
		if err := s.consumeArrow(*rod, lure); err != nil {
			return s.exchangeResult(err)
		}
		if err := s.fishPacket(s.stopMoving()); err != nil {
			return err
		}
		s.fishingSession = a
		s.mp -= d.Cost
		if err := s.send(s.bag().list(0), s.mana(), packet{0x64}.ints(1461, 0)); err != nil {
			return err
		}
		return s.fishPacket(packet{0xfe}.short(0x13).ints(s.selected.ObjectID, key.group, p.x, p.y, p.z).bytes(night, 0))
	}
	if a == nil || !a.fighting {
		return s.send(packet{37})
	}
	s.mp -= d.Cost
	s.startReuse(d.ID, d.DisplayLevel, now, d.Delay)
	good, pen, dmg := a.pull(d, rank, power, s.fishCharged, draw(100))
	s.fishCharged = false
	feedback := packet{0x64}.ints(1464, 0)
	if good != 0 {
		feedback = packet{0x64}.ints(1465+2*(d.ID-1313)+int32(good-1), 1, 1, dmg)
	}
	if err := s.send(s.mana(), feedback); err != nil {
		return err
	}
	if good == 1 && pen > 0 {
		if err := s.send(packet{0x64}.ints(1672-(d.ID-1313), 1, 1, pen)); err != nil {
			return err
		}
	}
	if err := s.fishPacket(a.status(s.selected.ObjectID, good, pen)); err != nil {
		return err
	}
	if a.hp == 0 || a.hp > 2*a.kind.HP {
		return s.endFish(a.hp == 0, draw, now)
	}
	return nil
}

func (a *angling) pull(d skillDefinition, rank int32, power float64, shot bool, roll int) (byte, int32, int32) {
	bonus := float64(a.rod.Level) * 0.1
	if shot {
		bonus *= 2
	}
	dmg := int32((a.rod.Damage + power + d.Bonus) * bonus)
	var penalty int32
	if rank <= d.DisplayLevel-2 {
		penalty = int32(float64(dmg) * 0.05)
		dmg -= penalty
	}
	a.anim = byte(d.ID - 1312)
	if roll > 90 {
		return 0, penalty, 0
	}
	if (d.ID == 1314) == (a.mode != a.deceptive) {
		a.hp = max(0, a.hp-dmg)
		return 1, penalty, dmg
	}
	a.hp += dmg
	return 2, penalty, dmg
}

func (a *angling) status(id int32, good byte, penalty int32) packet {
	return packet{0xfe}.short(0x16).ints(id, a.seconds, a.hp).bytes(a.mode, good, a.anim).ints(penalty).bytes(a.deceptive)
}

func (s *play) fishTick(now time.Time, draw func(int) int) error {
	a := s.fishingSession
	if s.health <= 0 {
		return s.endFish(false, draw, now)
	}
	if now.Before(a.next) {
		return nil
	}
	if !a.fighting {
		if !now.Before(a.deadline) {
			return s.endFish(false, draw, now)
		}
		a.next = a.next.Add(a.interval)
		if a.daylight || a.kind.Guts <= float64(draw(100)) {
			return nil
		}
		a.fighting = true
		a.hp, a.seconds = a.kind.HP, a.kind.Duration
		a.next = now.Add(time.Second)
		if a.grade == 2 && draw(100) >= 90 {
			a.deceptive = 1
		}
		if draw(100) >= 80 {
			a.mode = 1
		}
		if err := s.send(packet{0x64}.ints(1449, 0)); err != nil {
			return err
		}
		return s.fishPacket(packet{0xfe}.short(0x15).ints(s.selected.ObjectID, a.seconds, a.hp).bytes(a.mode, a.grade, a.deceptive))
	}
	if a.hp >= 2*a.kind.HP || a.seconds <= 0 {
		msg := int32(1450)
		if a.hp >= 2*a.kind.HP {
			msg = 1451
		}
		if err := s.send(packet{0x64}.ints(msg, 0)); err != nil {
			return err
		}
		return s.endFish(false, draw, now)
	}
	a.next = a.next.Add(time.Second)
	a.seconds--
	if a.mode != a.deceptive {
		a.hp += int32(a.kind.Regen)
	}
	if !a.skip {
		if draw(100) >= 70 {
			a.mode ^= 1
		}
		if a.grade == 2 && draw(100) >= 90 {
			a.deceptive ^= 1
		}
	}
	a.skip = !a.skip
	msg := a.status(s.selected.ObjectID, 0, 0)
	if a.anim == 0 {
		return s.send(msg)
	}
	return s.fishPacket(msg)
}
