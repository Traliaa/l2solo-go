// CT0 Formulas, HitChance, Attack, MagicSkillUse. See NOTICE.
// Level one, no effects or shots, against the starting Gremlin only.
package interlude

import (
	"math"
	"math/rand/v2"
	"time"
)

type bonusValue struct {
	Value int `xml:"val,attr"`
}
type hitBonus struct {
	Back  bonusValue `xml:"back"`
	Side  bonusValue `xml:"side"`
	Front bonusValue `xml:"front"`
	Dark  bonusValue `xml:"dark"`
	High  bonusValue `xml:"high"`
	Low   bonusValue `xml:"low"`
}
type impact struct {
	at     time.Time
	target *npc
	damage int32
	flags  byte
	spell  *windStrike
}

func (n *npc) health(now time.Time, damage int32) int32 {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.hp == 0 && !n.revive.IsZero() && !now.Before(n.revive) {
		n.hp = n.maxHP
		n.revive = time.Time{}
	}
	if damage > 0 && n.hp > 0 {
		n.hp = max(0, n.hp-damage)
		if n.hp == 0 && n.respawn > 0 {
			n.revive = now.Add(n.respawn)
		}
	}
	return n.hp
}
func status(n *npc, hp int32) packet { return packet{14}.ints(n.id, 2, 9, hp, 10, n.maxHP) }
func (s *play) mana() packet         { return packet{14}.ints(s.selected.ObjectID, 1, 11, s.mp) }
func (s *play) tick(now time.Time) error {
	var out []packet
	for len(s.pending) > 0 && !now.Before(s.pending[0].at) {
		h := s.pending[0]
		s.pending = s.pending[1:]
		n := h.target
		if n != s.visible[s.target] || n.health(now, 0) == 0 {
			continue
		}
		if h.spell != nil {
			s.mp -= h.spell.cost
			out = append(out, packet{0x76}.ints(s.selected.ObjectID, 1177, 1, 1, n.id), s.mana())
		}
		n.health(now, h.damage)
	}
	if s.hp == nil {
		s.hp = make(map[int32]int32)
	}
	for id, n := range s.visible {
		if !n.monster() {
			continue
		}
		hp := n.health(now, 0)
		old, known := s.hp[id]
		if known && hp == old {
			continue
		}
		s.hp[id] = hp
		if hp == 0 {
			out = append(out, packet{6}.ints(id).zero(24))
		} else if known && old == 0 {
			out = append(out, packet{0x12}.ints(id, 0), n.info(s.game.mods))
		}
		if s.target == id {
			out = append(out, status(n, hp))
		}
	}
	if err := s.send(out...); err != nil {
		return err
	}
	if n := s.auto; n != nil {
		if s.visible[s.target] != n || n.health(now, 0) == 0 {
			return s.stopAttack()
		}
		if !now.Before(s.ready) && len(s.pending) == 0 {
			t, _, weapon := s.bag().attributes(s.game.classes[s.selected.ClassID])
			return s.begin(now, n, t, weapon, nil)
		}
	}
	return nil
}
func (s *play) stopAttack() error {
	if s.auto == nil {
		return nil
	}
	s.auto = nil
	return s.send(packet{0x2c}.ints(s.selected.ObjectID))
}
func (b hitBonus) condition(p point, n *npc, night bool) (int, float64) {
	a := math.Atan2(float64(n.y-p.y), float64(n.x-p.x))
	if a < 0 {
		a += 2 * math.Pi
	}
	diff := absDelta(int32(a*32768/math.Pi), n.heading)
	bonus, proximity := b.Back.Value, 1.2
	switch {
	case diff >= 0x2000 && diff <= 0x6000 || diff >= 0xa000 && diff <= 0xe000:
		bonus, proximity = b.Side.Value, 1.1
	case diff > 0x6000 && diff < 0xa000:
		bonus, proximity = b.Front.Value, 1
	}
	if p.z-n.z > 50 {
		bonus += b.High.Value
	} else if n.z-p.z > 50 {
		bonus += b.Low.Value
	}
	if night {
		bonus += b.Dark.Value
	}
	return max(0, 100+bonus), proximity
}
func hitRate(accuracy, evasion int32, mod int) int {
	return min(980, max(275, int(88+2*(accuracy-evasion))*10*mod/100))
}
func randomFactor(spread int32) float64 {
	return 1 + float64(rand.Int32N(spread*2+1)-spread)/100
}
func (s *play) strike(now time.Time, n *npc, t template, dual bool) error {
	p := position(s.selected)
	period := 500000 / max(1, t.pSpeed)
	s.ready = now.Add(time.Duration(period) * time.Millisecond)
	mod, proximity := s.game.bonus.condition(p, n, gameMinutes(s.game.reference, now) < 360)
	chance := hitRate(t.accuracy, accuracy(n.data.Stats.Dex, 1, 0), mod)
	def := math.Trunc(n.data.Stats.Defence.Physical) * 0.9
	count := 1
	if dual {
		count = 2
	}
	msg := packet{5}.ints(s.selected.ObjectID)
	for i := 1; i <= count; i++ {
		h := impact{target: n, at: now.Add(time.Duration(period*int32(i)/(2*int32(count))) * time.Millisecond)}
		if chance < rand.IntN(1000) {
			h.flags = 0x80
		} else {
			d := 76 * t.attack * proximity / def
			if t.crit > rand.Int32N(1000) {
				h.flags = 0x20
				d *= 2
			}
			h.damage = int32(d*randomFactor(t.spread)) / int32(count)
		}
		s.pending = append(s.pending, h)
		msg = msg.ints(n.id, h.damage).bytes(h.flags)
		if i == 1 {
			msg = msg.ints(p.x, p.y, p.z).short(uint16(count - 1))
		}
	}
	return s.send(msg.ints(n.x, n.y, n.z))
}
func (s *play) cast(now time.Time, n *npc, t template, w *windStrike, armed bool) error {
	if s.mp < w.initial+w.cost || now.Before(s.reuse) || t.mSpeed <= 0 {
		return s.send(packet{0x25})
	}
	hit := max(550, int32(float64(w.hit)*333/float64(t.mSpeed)))
	reuse := int32(float32(w.reuse) * 333 / float32(t.mSpeed))
	s.reuse = now.Add(time.Duration(reuse) * time.Millisecond)
	s.ready = now.Add(time.Duration(hit) * time.Millisecond)
	s.mp -= w.initial
	def := math.Trunc(n.data.Stats.Defence.Magic) * factor(&t.mods.men, n.data.Stats.Men) * 0.9
	d := 91 * math.Sqrt(t.magic) * float64(w.power) / def
	if rand.IntN(100) == 99 {
		if rand.IntN(100) == 99 {
			d = 1
		} else {
			d /= 2
		}
	}
	crit := 5.0
	if armed {
		crit *= factor(&t.mods.wit, t.wit)
	}
	if crit > float64(rand.IntN(1000)) {
		d *= 4
	}
	s.pending = []impact{{target: n, at: s.ready, damage: int32(d * randomFactor(t.spread)), spell: w}}
	c := s.selected
	return s.send(packet{0x48}.ints(c.ObjectID, n.id, 1177, 1, hit, reuse, c.PosX, c.PosY, c.PosZ, 0, n.x, n.y, n.z), s.mana())
}
func (s *play) action(b []byte, now time.Time) error {
	c := s.selected
	s.advance(now)
	fail := func() error { return s.send(packet{0x25}) }
	if b[0] == 0x37 {
		if len(b) != 3 {
			return errPacket
		}
		if err := s.stopAttack(); err != nil {
			return err
		}
		s.pending = nil
		s.target = 0
		return s.send(packet{0x2a}.ints(c.ObjectID, c.PosX, c.PosY, c.PosZ, 0))
	}
	t, _, weapon := s.bag().attributes(s.game.classes[c.ClassID])
	n := s.visible[s.target]
	var w *windStrike
	if b[0] == 0x2f {
		if len(b) != 10 {
			return errPacket
		}
		for _, d := range t.skills {
			if d.ID == int32(le.Uint32(b[1:])) {
				w = d.Wind
				break
			}
		}
		if w == nil {
			return fail()
		}
	} else {
		if len(b) != 18 {
			return errPacket
		}
		id := int32(le.Uint32(b[1:]))
		n = s.visible[id]
		if n == nil || b[17] > 1 {
			return fail()
		}
		if s.target != id {
			if err := s.stopAttack(); err != nil {
				return err
			}
			s.target = id
			s.pending = nil
			var delta int32
			if n.monster() {
				delta = 1 - n.data.Level
			}
			out := []packet{packet{0xa6}.ints(id).short(uint16(delta)).ints(0), packet{0x29}.ints(c.ObjectID, id, c.PosX, c.PosY, c.PosZ, 0)}
			if n.monster() {
				out = append(out, status(n, n.health(now, 0)))
			}
			return s.send(out...)
		}
	}
	return s.begin(now, n, t, weapon, w)
}
func (s *play) begin(now time.Time, n *npc, t template, weapon int32, w *windStrike) error {
	c := s.selected
	fail := func() error { return s.send(packet{0x25}) }
	if n == nil || n.data.ID != 18342 || !n.monster() || n.health(now, 0) == 0 || now.Before(s.ready) || len(s.pending) > 0 || len(s.move.path) > 0 {
		return fail()
	}
	reach := t.reach
	if w != nil {
		reach = w.reach
	}
	distance := math.Hypot(math.Hypot(float64(n.x-c.PosX), float64(n.y-c.PosY)), float64(n.z-c.PosZ))
	if distance > float64(reach)+t.radius[c.Sex]+n.data.Radius.Value || s.game.geo == nil || !s.game.geo.canMoveToTarget(position(c), n.point, geoPolicy{avoidObstructed: true, pathfinding: true}) {
		if err := s.stopAttack(); err != nil {
			return err
		}
		return fail()
	}
	if weapon == 20 {
		t.spread = 6
	}
	if w != nil {
		if err := s.stopAttack(); err != nil {
			return err
		}
		return s.cast(now, n, t, w, weapon != 20)
	}
	dual := false
	for _, i := range s.bag() {
		if i.EquippedSlot == 7 {
			dual = i.def.mask == 16384
		}
	}
	if s.auto == nil {
		s.auto = n
		if err := s.send(packet{0x2b}.ints(s.selected.ObjectID)); err != nil {
			return err
		}
	}
	return s.strike(now, n, t, dual)
}
