package interlude

import (
	"math"
	"math/rand/v2"
	"time"
)

func enemyMagic(id int32) bool { return id == 1380 || id == 1395 || id == 1398 }

// Only an admitted opponent can be targeted. Capture both seat handles,
// visibility generation and object ID, never a pointer to another play.
func (s *play) enemyView(id int32) *peerView {
	seat := s.seat
	if id <= 0 || seat == nil || seat.deferred != nil || seat.opponent == nil || s.actor == nil || s.actor.match.Load() != seat {
		return nil
	}
	a := seat.opponent
	p := s.peers[a.id]
	v := a.view.Load()
	if p.actor != a || p.view == nil || !v.selectable(position(s.selected)) || v.generation != p.view.generation || v.seat == nil || v.seat.opponent != s.actor || a.match.Load() != v.seat {
		return nil
	}
	if id == a.id {
		return v
	}
	if p.view.pet.id != id || p.view.petDead || v.pet.id != id || v.petDead || v.pet.dead || v.pet.template == nil || v.pet.template.npc == nil || v.pet.template.controlID == manacles {
		return nil
	}
	return v
}

type enemyHit struct {
	spell             *attackSkill
	pet               int32
	magic, shot, crit float64
	from              point
	at                time.Time
}

func (s *play) castEnemyMagic(now time.Time, t template, w *attackSkill) error {
	fail := func() error { return s.send(packet{37}) }
	id, seat := s.target, s.seat
	v := s.enemyView(id)
	if v == nil || !s.ownsCharacter() || s.sitting || s.controlled(now, false) || len(s.move.path) != 0 || s.stall != nil || s.managing || t.fishingRod || t.mSpeed <= 0 || len(s.pending) != 0 || now.Before(s.ready) || now.Before(s.skillReuse[w.id]) || s.mp < w.initial+w.cost || s.game.geo == nil {
		return fail()
	}
	to, radius := v.point, v.radius
	pet := int32(0)
	if id != seat.opponent.id {
		pet = id
		to = v.pet.pos
		radius = v.pet.template.npc.Radius.Value
	} else if w.id != 1398 {
		return fail()
	}
	from := position(s.selected)
	if distance2(from, to) > float64(w.reach)+t.radius[s.selected.Sex]+radius || !s.game.geo.canSeeTarget(from, to) {
		return fail()
	}
	if w.consumeID != 0 && s.count(w.consumeID) < w.consumeCount {
		return fail()
	}
	if err := s.stopAttack(); err != nil {
		return err
	}
	if w.consumeID != 0 {
		if err := s.spendEnergyStones(w); err != nil {
			return s.exchangeResult(err)
		}
	}
	hit, shot := s.magicCharge(int32(float64(w.hit) * 333 / float64(t.mSpeed)))
	reuse := int32(float32(w.reuse) * 333 / float32(t.mSpeed))
	s.startReuse(w.id, w.rank, now, reuse)
	s.mp -= w.initial
	s.ready = now.Add(time.Duration(hit) * time.Millisecond)
	end := s.ready
	valid := func() *peerView {
		current := s.enemyView(id)
		if current == nil || current.seat != v.seat || current.generation != v.generation || seat != s.seat || s.target != id || !s.ownsCharacter() || s.mp < w.cost {
			return nil
		}
		return current
	}
	use := packet{0x48}.ints(s.actor.id, id, w.id, w.rank, hit, reuse, from.x, from.y, from.z, 0, to.x, to.y, to.z)
	cancel := func() error { return s.send(packet{0x49}.ints(s.actor.id), packet{37}) }
	land := func(at time.Time) error {
		if valid() == nil {
			return cancel()
		}
		stats, _, weapon := s.attributes()
		crit := stats.magicCriticalBase()
		if weapon != 20 {
			crit *= factor(&stats.mods.wit, stats.wit)
		}
		h := &enemyHit{w, pet, stats.magic, shot, crit, position(s.selected), at}
		select {
		case v.seat.hits <- matchHit{enemy: h}:
		default:
			return cancel()
		}
		s.mp -= w.cost
		if shot > 1 {
			if err := s.reload(2); err != nil {
				return err
			}
		}
		return s.send(s.mana())
	}
	s.pending = []impact{{spell: w, at: end.Add(-shieldFlight), support: func(time.Time) error {
		current := valid()
		if current == nil {
			return cancel()
		}
		target := current.point
		if pet != 0 {
			target = current.pet.pos
		}
		origin := position(s.selected)
		if distance3(origin, target) >= float64(w.escape)+math.Trunc(t.radius[s.selected.Sex]) || hit > 550 && !s.game.geo.canSeeTarget(origin, target) {
			return cancel()
		}
		s.pending = append(s.pending, impact{spell: w, at: end, support: land})
		return nil
	}}}
	return s.send(use, packet{0x76}.ints(s.actor.id, w.id, w.rank, 1, id), s.mana())
}

func (h enemyHit) chance(level, men int32, def float64) float64 {
	w := h.spell
	if w.id == 1395 {
		if w.magicLevel > 0 && level > w.magicLevel+9 {
			return 0
		}
		return float64(w.activation)
	}
	if def <= 0 {
		return 0
	}
	magic := h.magic
	if h.shot == 4 {
		magic *= 4
	}
	base := (w.magicLevel-level+3)*w.levelBonus + w.activation + 30 - men
	return min(90, max(10, float64(base)*math.Sqrt(magic)*11/def*1.01))
}

func magicAffected(magic, def, gaussian float64) bool {
	return magic > 0 && def > 0 && (2*magic-def)/(2*magic+def)+0.5*gaussian > 0
}
func (h enemyHit) drain(level, capacity int32, def float64, shield shieldResult, roll func(int) int) int32 {
	if shield.perfect {
		return 1
	}
	def += float64(shield.defence)
	if def <= 0 || capacity <= 0 {
		return 0
	}
	damage := math.Sqrt(h.magic*h.shot) * float64(h.spell.power) * (float64(capacity) / 97) / def
	if roll(100) >= 100-int(math.Round(math.Pow(1.3, float64(level-h.spell.magicLevel)))) {
		damage /= 2
	}
	if float64(roll(1000)) < h.crit {
		damage *= 3
	}
	return int32(min(float64(capacity), damage))
}
func (s *play) receiveEnemy(h enemyHit, now time.Time, draw float64) error {
	if s.seat == nil || s.actor.match.Load() != s.seat || !s.ownsCharacter() {
		return nil
	}
	if h.pet == 0 {
		if h.spell.id != 1398 || s.blocksInstantRecovery(now) {
			return nil
		}
		t, _, _ := s.attributes()
		if !magicAffected(h.magic, float64(t.mDef), rand.NormFloat64()) {
			return nil
		}
		sh := s.bag().blockMelee(position(s.selected), s.selected.Heading, h.from, t, rand.Int32N)
		loss := min(s.mp, h.drain(t.level, int32(t.mp), float64(t.mDef), sh, rand.IntN))
		s.mp -= loss
		for id, b := range s.boosts {
			if b.group == "SLEEP" {
				delete(s.boosts, id)
			}
		}
		s.publishPeer()
		return s.manaBurnNotice(loss, s.mana(), s.effects(now))
	}
	if !s.liveRecoveryPet(h.pet, now) || s.blocksServitorRecovery(now) {
		return nil
	}
	w := s.pet.template
	level, capMP := w.npc.Level, w.stats["org_mp"]
	var def float64
	stored := s.career != nil && !s.pet.servitor()
	if stored {
		l, stats := s.career.pet.xp.stats(w)
		level, capMP, def = l, stats["org_mp"], s.petStats(now).mDef
	} else {
		def = s.companionStats(now).mDef
	}
	if h.spell.id == 1398 {
		if !magicAffected(h.magic, def, rand.NormFloat64()) {
			return nil
		}
		loss := h.drain(level, capMP, def, shieldResult{}, rand.IntN)
		if stored {
			if err := s.changePet(func(r *petRow) error {
				if r.Hp <= 0 {
					return errRefused
				}
				loss = min(loss, r.Mp)
				r.Mp -= loss
				return nil
			}); err != nil {
				return err
			}
		} else {
			before := s.companion.mp
			loss = min(loss, before)
			s.companion.mp -= loss
			if err := s.persistPet(now, true); err != nil {
				s.companion.mp = before
				return err
			}
		}
		return s.manaBurnNotice(loss, s.recoveryInfo())
	}
	if draw*100 >= h.chance(level, w.npc.Stats.Men, def) {
		return nil
	}
	switch h.spell.id {
	case 1395:
		if err := s.removePet(true); err != nil {
			return err
		}
		return s.send(packet{0x64}.ints(1521, 0))
	case 1380:
		s.startBetrayal(h, now)
	}
	return nil
}
func (s *play) manaBurnNotice(loss int32, out ...packet) error {
	s.game.mu.Lock()
	if s.actor.match.Load() == s.seat {
		s.game.notifyLocked(s.seat.opponent, packet{0x64}.ints(1867, 1, 1, loss))
	}
	s.game.mu.Unlock()
	return s.send(out...)
}
