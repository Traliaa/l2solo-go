// CT0 Formulas, HitChance, Attack, MagicSkillUse. See NOTICE.
// Starting weapons and spells against the starting Gremlin, with weapon charges.
package interlude

import (
	"context"
	"log/slog"
	"math"
	"math/rand/v2"
	"time"

	"l2solo/internal/storage"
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
	witness       *witnessCast
	sweepClaim    *spoilClaim
	servitorID    int32
	melee         bool
	announced     bool
	poleSecondary bool
	allies        []knownPeer
	healPets      []knownPeer
	center        point
	channel       *spellChannel
	targets       []*npc
	support       func(time.Time) error
	recipient     knownPeer
	shot          float64
	launch        bool
	checkSight    bool
	charged       bool
	heal          *skillDefinition
	at            time.Time
	target        *npc
	damage        int32
	flags         byte
	spell         *attackSkill
}

func (n *npc) health(now time.Time, damage int32) int32 {
	if n.raid != nil {
		n.raid.refresh(n, now, rand.Int32N)
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.healthLocked(now, damage)
}
func (n *npc) healthLocked(now time.Time, damage int32) int32 {
	n.regenerate(now)
	if n.raid == nil && n.hp == 0 && (n.control == nil || !n.control.destroyed.Load()) && !n.revive.IsZero() && !now.Before(n.revive) {
		n.moved.Store(nil)
		n.battle = battle{}
		if n.castleGuard {
			n.passiveUntil = now.Add(10 * time.Second)
		}
		n.hp = n.maxHP
		n.revive = time.Time{}
	}
	if damage > 0 && n.hp > 0 && !n.stone(now) {
		if n.castleGuard {
			n.woundedUntil = now.Add(15 * time.Second)
			delete(n.curses, "SLEEP")
		}
		n.hp = max(0, n.hp-damage)
		if n.hp == 0 && n.castleTower {
			n.destroyed.Store(true)
		}
		if n.hp == 0 && n.raid != nil {
			n.raid.deathLocked(n, now, rand.Int32N)
		} else if n.hp == 0 && n.respawn > 0 {
			n.revive = now.Add(n.respawn)
		}
	}
	return n.hp
}
func status(n *npc, hp int32) packet { return packet{14}.ints(n.id, 2, 9, hp, 10, n.maxHP) }
func (s *play) mana() packet         { return packet{14}.ints(s.selected.ObjectID, 1, 11, s.mp) }
func (s *play) applyHeal(to *play, t template, capHP float64, d *skillDefinition, charged bool) error {
	s.mp -= d.Cost
	mul, bonus := 2.0, 0.0
	if charged {
		bonus = float64(d.Cost)
		if s.game.defs[s.shots.loaded[2]].handler == "BlessedSpiritShot" {
			bonus *= 2.4
			mul = 4
		}
		if err := s.reload(2); err != nil {
			return err
		}
	}
	if !to.blocksInstantRecovery(s.commandTime()) {
		to.health = min(capHP, to.health+to.healAmount(d.Bonus+bonus+math.Sqrt(mul*t.magic)))
	}
	return nil
}

// CT0 Creature.onHitTimer and Player.sendDamageMessage. Each ordinary hit
// has its own result, including each half of a dual attack.
func (s *play) reportHit(h impact) error {
	if h.flags&0x80 != 0 {
		return s.send(packet{0x64}.ints(43, 0))
	}
	damage := packet{0x64}.ints(35, 1, 1, h.damage)
	if h.flags&0x20 != 0 {
		return s.send(packet{0x64}.ints(44, 0), damage)
	}
	return s.send(damage)
}

func (s *play) tick(now time.Time) error {
	if err := s.tickWithNPCs(now, nil); err != nil {
		return err
	}
	if s.actor != nil && s.health <= 0 && !s.worldBot && !s.reviveOffer {
		if err := s.receivePartyRaise(now); err != nil {
			return err
		}
	}
	if err := s.gmTick(); err != nil {
		return err
	}
	if err := s.marketTick(now); err != nil {
		return err
	}
	return s.serveOrder()
}

// A local owner may supply its own NPC observer. Network sessions always
// follow the per-connection status and packet path.
func (s *play) tickWithNPCs(now time.Time, observe func(*play, time.Time) error) error {
	if len(s.shadowDue) != 0 {
		if err := s.shadowTick(now); err != nil {
			return err
		}
	}
	if s.actor != nil && s.game != nil && s.game.sepulcherEntry.stage != nil {
		if err := s.tickTomb(now); err != nil {
			return err
		}
	}
	if s.energy.expire(now) {
		if err := s.send(s.penaltyStatus()); err != nil {
			return err
		}
	}
	if !s.unicornAt.IsZero() && !now.Before(s.unicornAt) {
		s.spawnUnicorn(now)
	}
	if err := s.matchTickAt(now); err != nil {
		return err
	}
	if s.pet.id != 0 && s.sinEater() {
		if err := s.sinTick(); err != nil {
			return err
		}
	} else if s.pet.id != 0 && s.game.report.BigAdventure {
		if err := s.dragonTick(now); err != nil {
			return err
		}
	}
	if s.fishingSession != nil {
		if err := s.fishTick(now, rand.IntN); err != nil {
			return err
		}
	}
	if !s.bugbears.IsZero() && !now.Before(s.bugbears) {
		s.bugbears = time.Time{}
		if s.journal[231] > 0 {
			s.spawnDwarf(20150)
		}
	}
	if !s.digUntil.IsZero() || s.journal[24] == 3 {
		if err := s.lidiaTick(now); err != nil {
			return err
		}
	}
	if s.forestActive {
		s.forestTick(now)
	}
	if s.guide.page != nil {
		if err := s.guideTick(now); err != nil {
			return err
		}
	}
	if err := s.careerTick(now); err != nil {
		return err
	}
	if err := s.dutyTick(now); err != nil {
		return err
	}
	if err := s.knightTick(now); err != nil {
		return err
	}
	if s.actor != nil {
		if err := s.proofTick(now); err != nil {
			return err
		}
		if err := s.tutorialTick(now); err != nil {
			return err
		}
		if err := s.syncCastle(now); err != nil {
			return err
		}
		if err := s.companionTick(now); err != nil {
			return err
		}
		if err := s.trapTick(now); err != nil {
			return err
		}
		if err := s.showCastle(); err != nil {
			return err
		}
		if err := s.syncPartyLoot(); err != nil {
			return err
		}
		if err := s.partyTick(now); err != nil {
			return err
		}
		if err := s.socialTick(); err != nil {
			return err
		}
		if err := s.updateLife(now); err != nil {
			return err
		}
	}
	if err := s.trialKillTick(now); err != nil {
		return err
	}
	var out []packet
	for len(s.pending) > 0 && !now.Before(s.pending[0].at) {
		h := s.pending[0]
		s.pending = s.pending[1:]
		if h.channel != nil {
			if err := s.channelTick(h); err != nil {
				return err
			}
			continue
		}
		if h.support == nil && h.spell != nil && !resurrectionBlessing(h.spell.id) && h.spell.id != 341 && h.spell.id != 1409 && !seedSpell(h.spell.id) && !protection(h.spell.id) && !memberBlessing(h.spell.id) && elementalSpell(h.spell.id) {
			if err := s.elementImpact(h, now, rand.IntN); err != nil {
				return err
			}
			continue
		}
		if h.recipient.actor != nil && h.launch {
			if err := s.launchShield(h); err != nil {
				return err
			}
			continue
		}
		if h.spell != nil && (h.spell.heal > 0 || h.spell.cure > 0) {
			if err := s.finishRestoration(h); err != nil {
				return err
			}
			continue
		}
		if h.spell != nil && (!trackedFighterSelf(h.spell.id) || h.support == nil) && (h.spell.modifier != nil || h.spell.id == 1409 || h.spell.id == 1324) {
			if err := s.modifierImpact(now, h, rand.IntN(100)); err != nil {
				return err
			}
			continue
		}
		if h.support != nil {
			if err := h.support(now); err != nil {
				return err
			}
			continue
		}
		if d := h.heal; d != nil {
			t, _, _ := s.attributes()
			if s.mp < d.Cost {
				out = append(out, packet{0x49}.ints(s.selected.ObjectID))
				continue
			}
			if err := s.applyHeal(s, t, t.hp, d, h.charged); err != nil {
				return err
			}
			out = append(out, s.vitals())
			continue
		}
		n := h.target
		if h.spell != nil && starterPhysical(h.spell.id) {
			if n != nil && s.visible[n.id] == n {
				if err := s.physicalImpact(now, h, n); err != nil {
					return err
				}
			}
			continue
		}
		if h.spell.directMysticAttack() {
			if s.health <= 0 || n == nil || s.visible[n.id] != n {
				out = append(out, packet{0x49}.ints(s.selected.ObjectID))
				continue
			}
			if h.launch {
				from, to := position(s.selected), n.location()
				radius := math.Trunc(s.game.classes[s.selected.ClassID].radius[s.selected.Sex])
				if distance3(from, to) >= float64(h.spell.escape)+radius || h.checkSight && (s.game.geo == nil || !s.game.geo.canSeeTarget(from, to)) {
					out = append(out, packet{0x49}.ints(s.selected.ObjectID))
					continue
				}
				h.launch = false
				h.at = h.at.Add(shieldFlight)
				s.pending = append(s.pending, h)
				continue
			}
		} else if n == nil || !h.poleSecondary && n != s.visible[s.target] || h.poleSecondary && (s.visible[n.id] != n || !s.poleHostile(n)) {
			continue
		}
		if h.spell != nil && (h.spell.id == 42 || h.spell.id == 254) {
			if err := s.spoilImpact(h, now); err != nil {
				return err
			}
			continue
		}
		// CT0 charges a launched direct spell even if its visible victim died.
		// Never feed that corpse to damage, drain or reward processing.
		dead := n.health(now, 0) == 0
		if dead && !h.spell.directMysticAttack() {
			if h.spell == nil && !h.poleSecondary {
				out = append(out, packet{0x25})
			}
			continue
		}
		if h.spell == nil {
			if err := s.reportHit(h); err != nil {
				return err
			}
		}
		if h.spell != nil && h.spell.curse != nil {
			if err := s.curseHit(n, h, now, rand.IntN(100)); err != nil {
				return err
			}
			continue
		}
		if h.spell != nil && h.spell.physical() {
			if err := s.physicalImpact(now, h, n); err != nil {
				return err
			}
			continue
		}
		if h.spell != nil {
			if s.mp < h.spell.cost {
				out = append(out, packet{0x49}.ints(s.selected.ObjectID))
				continue
			}
			s.mp -= h.spell.cost
			if h.charged {
				if err := s.reload(2); err != nil {
					return err
				}
			}
			if !h.announced {
				out = append(out, packet{0x76}.ints(s.selected.ObjectID, h.spell.id, h.spell.rank, 1, n.id))
			}
			out = append(out, s.mana())
		}
		if dead {
			continue
		}
		if h.spell != nil && h.spell.id == 70 {
			if s.invincible(now) || now.Before(s.boosts[1411].until) {
				continue
			}
			// HpDrain samples the original victim's resistance at impact.
			t, _, weapon := s.attributes()
			h.damage = elementDamage(t, n, h.spell, h.shot, s.spellAttribute(n, h.spell, now), weapon != 20, now, rand.IntN)
		}
		var applied int32
		if err := s.landMeasured(n, now, h.damage, false, &applied); err != nil {
			return err
		}
		if applied > 0 && h.spell == nil && n.data.ID == 27181 && s.game.dwarves != nil && s.game.dwarves.pages[503] != nil {
			if err := s.graveHit(n, now); err != nil {
				return err
			}
		}
		if h.melee && applied > 0 && s.health > 0 {
			if amount := meleeAbsorption(s.boosts, now, h.damage, applied); amount > 0 {
				s.health = s.recoverHP(s.base().hp, amount)
				out = append(out, s.vitals())
			}
		}
		if applied > 0 && h.spell != nil && h.spell.drain > 0 && s.health > 0 {
			t, _, _ := s.attributes()
			s.health = s.recoverHP(t.hp, float64(applied)*h.spell.drain)
			out = append(out, s.vitals())
		}
	}
	visible := s.visible
	if observe != nil {
		if err := observe(s, now); err != nil {
			return err
		}
		visible = nil
	} else if s.hp == nil {
		s.hp = make(map[int32]int32)
	}
	for id, n := range visible {
		if !n.combatResponder() {
			continue
		}
		if s.actor != nil {
			if err := s.respond(n, now); err != nil {
				return err
			}
		}
		hp := n.health(now, 0)
		old, known := s.hp[id]
		if hp == 0 && n.raid != nil && n != n.raid.boss && n.raid.down.Load() {
			if !known || old != -1 {
				out = append(out, packet{0x12}.ints(id, 0))
			}
			s.hp[id] = -1
			s.loseNPCSelection(id)
			continue
		}
		if known && hp == old {
			continue
		}
		s.hp[id] = hp
		if hp == 0 {
			out = append(out, packet{6}.ints(id).zero(24))
		} else if known && old <= 0 {
			out = append(out, packet{0x12}.ints(id, 0), n.info(s.game.mods))
		}
		if s.target == id {
			out = append(out, status(n, hp))
		}
	}
	if err := s.send(out...); err != nil {
		return err
	}
	if s.actor != nil {
		if s.shieldWalk != nil {
			if err := s.followShield(now); err != nil {
				return err
			}
		}
		if s.closingOn != nil {
			if err := s.followTick(now); err != nil {
				return err
			}
		}
		if id := s.approaching; id != 0 && len(s.move.path) == 0 && len(s.move.remaining) == 0 {
			s.approaching = 0
			if s.health > 0 {
				if err := s.talk(s.visible[id], 0); err != nil {
					return err
				}
			}
		}
		if s.picking != 0 && s.seen[s.picking] == nil {
			s.picking = 0
			if err := s.send(s.stopMoving(), packet{37}); err != nil {
				return err
			}
		}
		if s.picking != 0 && len(s.move.path) == 0 && len(s.move.remaining) == 0 {
			id := s.picking
			s.picking = 0
			if s.health > 0 && s.seen[id] != nil {
				if err := s.pick(id, now); err != nil {
					return err
				}
			}
		}
		if err := s.syncLoot(now); err != nil {
			return err
		}
	}
	if n := s.auto; n != nil {
		if s.visible[s.target] != n || n.health(now, 0) == 0 {
			return s.stopAttack()
		}
		if !now.Before(s.ready) && !now.Before(s.autoNext) && len(s.pending) == 0 && len(s.move.path) == 0 {
			t, _, weapon := s.attributes()
			return s.attackOrFollow(now, n, t, weapon, nil)
		}
	}
	return nil
}
func (s *play) stopAttack() error {
	if s.auto == nil {
		return nil
	}
	s.auto = nil
	s.autoNext = time.Time{}
	return s.send(packet{0x2c}.ints(s.selected.ObjectID))
}

// LocationUtil.calculateHeadingFrom truncates after scaling degrees.
// Replacing the decimal constant with 65536/360 changes sector boundaries.
func combatHeading(from, to point) int32 {
	return int32(combatDirection(from, to) * 182.044444444)
}

func combatDirection(from, to point) float64 {
	degrees := math.Atan2(float64(to.y-from.y), float64(to.x-from.x)) * (180 / math.Pi)
	if degrees < 0 {
		degrees += 360
	}
	return degrees
}

func (b hitBonus) condition(p point, n *npc, night bool) (int, float64) {
	loc, heading := n.pose()
	return b.facing(p, loc, heading, night)
}
func (b hitBonus) facing(p, loc point, heading int32, night bool) (int, float64) {
	diff := absDelta(combatHeading(p, loc), heading)
	bonus, proximity := b.Back.Value, 1.2
	switch {
	case diff >= 0x2000 && diff <= 0x6000 || diff >= 0xa000 && diff <= 0xe000:
		bonus, proximity = b.Side.Value, 1.1
	case diff > 0x6000 && diff < 0xa000:
		bonus, proximity = b.Front.Value, 1
	}
	if p.z-loc.z > 50 {
		bonus += b.High.Value
	} else if loc.z-p.z > 50 {
		bonus += b.Low.Value
	}
	if night {
		bonus += b.Dark.Value
	}
	return max(0, 100+bonus), proximity
}
func hitRate(accuracy, evasion int32, mod int) int {
	// CT0 Formulas.calcHitMiss truncates after applying the condition bonus.
	base := (80 + 2*(accuracy-evasion)) * 10
	return min(980, max(200, int(float64(base)*(float64(mod)/100))))
}
func randomFactor(spread int32) float64 {
	return rollFactor(spread, rand.Int32N)
}
func rollFactor(spread int32, roll func(int32) int32) float64 {
	return 1 + float64(roll(spread*2+1)-spread)/100
}

// CT0 calcPhysDam applies the floor after spread but before the dual-hit split.
func autoPhysicalDamage(d float64) int32 {
	if d <= 0 {
		return 0
	}
	if d < 1 {
		return 1
	}
	return int32(d)
}

func (s *play) strike(now time.Time, n *npc, t template, roll func(int32) int32) error {
	p := position(s.selected)
	s.actor.markOffense(now)
	period := 500000 / max(1, t.pSpeed)
	s.ready = now.Add(time.Duration(period) * time.Millisecond)
	mod, proximity := s.game.bonus.condition(p, n, gameMinutes(s.game.reference, now) < 360)
	chance := hitRate(t.accuracy, n.combatEvasion(now), mod)
	def := n.activeFactor("PD_UP", now) * n.shadeDefence(now) * math.Trunc(n.data.Stats.Defence.Physical) * (float64(n.data.Level+89) / 100)
	// CT0 passes the full period to doAttackHitByBow even on a miss.
	// A bow occupies both hands but schedules only one impact.
	count := 1
	hitDelay := period / 2
	bow := false
	var extra []*npc
	for _, item := range s.bag() {
		if item.EquippedSlot != 7 {
			continue
		}
		if item.def.bow {
			bow = true
			hitDelay = period
		} else if item.def.pole {
			extra = s.poleTargets(n, t, item.def, now)
		} else if item.def.mask == 16384 {
			count = 2
		}
		break
	}
	// Creature.doAttackHitByDual decides both misses before either critical roll.
	var missed [2]bool
	for i := range count {
		missed[i] = chance < int(roll(1000))
	}
	charged, used := s.shots.loaded[1] != 0, false
	msg := packet{5}.ints(s.selected.ObjectID)
	percent := 85.0
	for i := 1; i <= count+len(extra); i++ {
		target := n
		at := now.Add(time.Duration(hitDelay*int32(i)/int32(count)) * time.Millisecond)
		var miss bool
		if i > count {
			target = extra[i-count-1]
			at = now.Add(time.Duration(hitDelay) * time.Millisecond)
			mod, proximity = s.game.bonus.condition(p, target, gameMinutes(s.game.reference, now) < 360)
			miss = hitRate(t.accuracy, target.combatEvasion(now), mod) < int(roll(1000))
			def = target.activeFactor("PD_UP", now) * target.shadeDefence(now) * math.Trunc(target.data.Stats.Defence.Physical) * (float64(target.data.Level+89) / 100)
		} else {
			miss = missed[i-1]
		}
		h := impact{melee: !bow, target: target, at: at, poleSecondary: i > count}
		if charged {
			h.flags = 0x10 | shotGrade[s.game.defs[s.shots.loaded[1]].grade]
		}
		if miss {
			h.flags |= 0x80
		} else {
			d := 76 * t.attack * proximity / def
			if charged {
				d *= 2
				used = true
			}
			if t.autoCritical(proximity, roll(1000)) {
				h.flags |= 0x20
				d = d*2*max(1, t.traits.criticalDamage)*t.criticalPosition(proximity)*s.powerStat(4699, "critDmg", 1) + t.critAdd*77/def
			}
			// Formulas.calcAttackTraitBonus precedes both spread rolls and the floor.
			weaponBonus := 1.0
			if bow {
				weaponBonus = target.bowMultiplier(now)
			}
			d *= s.attackTraits(now, target.data, weaponBonus)
			// Player.ini 0.1.27 enables the extra auto-attack roll.
			d *= rollFactor(t.spread, roll)
			d *= rollFactor(t.spread, roll)
			if t.traits.fire > 0 && d > 0 {
				h.damage = int32(max(1, d)*target.elementBonus(&attackSkill{element: 0, elementPower: t.traits.fire}, now)) / int32(count)
			} else {
				h.damage = autoPhysicalDamage(d) / int32(count)
			}
			// Creature.doAttackHitByBow casts calcPhysDam before scaling.
			if bow && s.game.distanceBowDamage {
				h.damage = rangedBowDamage(h.damage, p, target.location())
			}
		}
		if h.poleSecondary {
			h.damage = int32(float64(h.damage) * percent / 100)
			percent /= 1.15
		}
		s.pending = append(s.pending, h)
		msg = msg.ints(target.id, h.damage).bytes(h.flags)
		if i == 1 {
			msg = msg.ints(p.x, p.y, p.z).short(uint16(count + len(extra) - 1))
		}
	}
	loc := n.location()
	msg = msg.ints(loc.x, loc.y, loc.z)
	if err := s.send(msg); err != nil {
		return err
	}
	s.observeAttack(n, p, loc, msg)
	if used {
		return s.reload(1)
	}
	return nil
}
func (s *play) cast(now time.Time, n *npc, t template, w *attackSkill, armed bool) error {
	return s.castPoint(now, n, t, w, armed, point{})
}
func (s *play) castPoint(now time.Time, n *npc, t template, w *attackSkill, armed bool, center point) error {
	// Area.java checks the centre before collecting any neighbours.
	if w.id == 1181 && (!s.areaMonster(n) || s.visible[n.id] != n || n.health(now, 0) <= 0) {
		return s.send(packet{0x25})
	}
	if w.id == 1429 && !s.gateCaster() {
		return s.send(packet{37})
	}
	if fieldMagic(w.id) && (w.field == nil || s.seat != nil && s.seat.olympiad) {
		return s.send(packet{0x25})
	}
	if !s.seeds.permits(w.id, now) || s.health <= float64(w.hpCost) || s.mp < w.initial+w.cost || now.Before(s.skillReuse[w.id]) || t.mSpeed <= 0 {
		return s.send(packet{0x25})
	}
	if need := requiredForce(w.id); need > 0 {
		f := s.boosts[5105]
		if s.actor == nil || s.seat != nil && s.seat.olympiad || f.level < need || !now.Before(f.until) {
			return s.send(packet{37})
		}
	}
	if w.consumeID != 0 {
		if !s.ownsCharacter() || s.stall != nil || s.managing || s.fishingSession != nil || s.count(w.consumeID) < w.consumeCount {
			return s.send(packet{37})
		}
		if err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
			return s.spend(ctx, q, s.findItem(w.consumeID), w.consumeCount)
		}); err != nil {
			return s.exchangeResult(err)
		}
		if err := s.send(s.bag().list(0)); err != nil {
			return err
		}
	}
	if song(w.id) {
		return s.castSong(now, t, w)
	}
	if hateAura(w.id) {
		return s.castHateAura(now, t, w)
	}
	if channelMagic(w.id) {
		return s.beginChannel(now, w, center)
	}
	hit, mult := w.hit+w.cool, 1.0
	if !battleSymbol(w.id) {
		hit, mult = s.magicCharge(int32(float64(hit) * 333 / float64(t.mSpeed)))
	}
	reuse := int32(float32(w.reuse) * 333 / float32(t.mSpeed))
	reuse = int32(float64(reuse) * s.powerStat(4703, "mReuse", 1))
	if w.id == 1429 || w.field != nil || requiredForce(w.id) > 0 {
		reuse = w.reuse
	}
	s.startReuse(w.id, w.rank, now, reuse)
	if w.id == 1177 {
		s.reuse = now.Add(time.Duration(reuse) * time.Millisecond)
	}
	s.ready = now.Add(time.Duration(hit) * time.Millisecond)
	s.mp -= w.initial
	if w.field != nil {
		return s.beginField(w, center, hit, mult > 1)
	}
	if elementalSpell(w.id) {
		var targets []*npc
		if !careerChant(w.id) && !servitorTarget(w.id) {
			targets = s.spellTargets(n, w, now, rand.IntN)
		}
		s.pending = []impact{{targets: targets, target: n, launch: true, checkSight: hit > 550, at: s.ready.Add(-400 * time.Millisecond), spell: w, charged: mult > 1, shot: mult}}
		if w.id == 1229 {
			s.capturePartyHeal(&s.pending[0], now)
		}
		c, loc, id := s.selected, s.pet.pos, s.pet.id
		if servitorTarget(w.id) {
			s.pending[0].servitorID = id
		}
		if w.aura {
			loc, id = position(c), c.ObjectID
		}
		if n != nil {
			loc, id = n.location(), n.id
		}
		if !w.aura {
			c.Heading = combatHeading(position(c), loc)
		}
		use := packet{0x48}.ints(c.ObjectID, id, w.id, w.rank, hit, reuse, c.PosX, c.PosY, c.PosZ, 0, loc.x, loc.y, loc.z)
		// Creature.beginCast uses the original target list. Channels, fields,
		// summons and party effects resolve targets through their own paths.
		if s.inside && s.actor != nil && !s.actor.mapBot && s.seat == nil && w.fixedAreaMagic() && (n != nil || w.aura) {
			s.pending[0].announced = true
			return s.sendWithArea(&s.pending[0], use, s.mana())
		}
		return s.send(use, s.mana())
	}
	var damage int32
	if w.id != 70 {
		def := n.spellDefence(now) * math.Trunc(n.data.Stats.Defence.Magic) * factor(&t.mods.men, n.data.Stats.Men) * (float64(n.data.Level+89) / 100)
		d := 91 * math.Sqrt(mult*t.magic) * float64(w.power) / def
		fail := int(math.Round(math.Pow(1.3, float64(n.data.Level-w.magicLevel))))
		if rand.IntN(100) >= 100-fail {
			if rand.IntN(100) >= 100-fail {
				d = 1
			} else {
				d /= 2
			}
		}
		crit := t.magicCriticalBase()
		if armed {
			crit *= factor(&t.mods.wit, t.wit)
		}
		if crit > float64(rand.IntN(1000)) {
			d *= 4
		}
		if w.power == 0 {
			d = 0
		}
		damage = int32(d * randomFactor(t.spread))
	}
	s.pending = []impact{{target: n, at: s.ready, damage: damage, spell: w, charged: mult > 1, shot: mult}}
	if w.directMysticAttack() && w.escape > 0 {
		h := &s.pending[0]
		h.at = h.at.Add(-shieldFlight)
		h.launch, h.checkSight = true, hit > 550
	}
	c := s.selected
	loc := n.location()
	c.Heading = combatHeading(position(c), loc)
	return s.sendCastStart(&s.pending[0], n.id, loc, hit, reuse)
}
func (s *play) action(b []byte, now time.Time) error {
	if len(b) == 18 && (b[0] == 4 || b[0] == 10) && now.Before(s.summonSpawnUntil) && s.actionTargetExists(int32(le.Uint32(b[1:])), b[0] == 4, now) {
		s.summonSpawnUntil = time.Time{}
	}
	// RequestMagicSkillUse resolves the skill before onActionRequest.
	if len(b) == 10 && b[0] == 0x2f && now.Before(s.summonSpawnUntil) && s.selected != nil && s.health > 0 {
		id := int32(le.Uint32(b[1:]))
		for _, d := range s.base().shownSkills() {
			if id > 0 && (d.ID == id || d.DisplayID == id) && (d.Mode != "T" || s.mount == 0) {
				s.summonSpawnUntil = time.Time{}
				break
			}
		}
	}
	return s.skillAction(b, now, nil)
}
func (s *play) skillAction(b []byte, now time.Time, center *point) error {
	if center != nil && (len(b) != 10 || !groundMagic(int32(le.Uint32(b[1:])))) {
		return s.send(packet{37})
	}
	if len(b) > 0 && b[0] == 0x2f && s.selected != nil && s.bag().dressed() {
		if len(b) == 10 && s.health > 0 && len(s.pending) == 0 && !s.controlled(now, false) &&
			s.formalSkillBlocked(int32(le.Uint32(b[1:])), center != nil) {
			return s.send(packet{0x64}.ints(1604, 0))
		}
		return s.send(packet{37})
	}
	c := s.selected
	if s.expireBoosts(now) {
		if err := s.send(s.effects(now), s.info()); err != nil {
			return err
		}
	}
	if s.sitting && (len(b) != 10 || b[0] != 0x2f || le.Uint32(b[1:]) != 226) {
		return s.send(packet{37})
	}
	s.advance(now)
	if s.picking != 0 && len(b) == 18 && b[0] == 4 && b[17] == 0 && int32(le.Uint32(b[1:])) == s.picking {
		// Release the repeated click without cancelling the active route.
		return s.send(packet{0x25})
	}
	if s.closingOn != nil || s.picking != 0 || s.shieldWalk != nil {
		s.shieldWalk = nil
		s.move.path = nil
		s.move.remaining = nil
		s.closingOn, s.closingSpell = nil, nil
	}
	s.approaching = 0
	s.page = ""
	s.npcMenu = npcMenu{}
	s.picking = 0
	fail := func() error { return s.send(packet{0x25}) }
	if err := s.syncCastle(now); err != nil {
		return err
	}
	if b[0] == 4 && len(b) == 18 && b[17] == 0 && s.seat != nil {
		id := int32(le.Uint32(b[1:]))
		if v := s.enemyView(id); v != nil && v.pet.id == id {
			if len(s.pending) > 0 {
				return fail()
			}
			if err := s.stopAttack(); err != nil {
				return err
			}
			s.target = id
			return s.send(packet{0xa6}.ints(id).short(0).ints(0), packet{0x29}.ints(c.ObjectID, id, c.PosX, c.PosY, c.PosZ, 0))
		}
	}
	if b[0] == 4 && len(b) == 18 && b[17] == 0 && s.liveRecoveryPet(int32(le.Uint32(b[1:])), now) {
		if len(s.pending) > 0 {
			return fail()
		}
		if err := s.stopAttack(); err != nil {
			return err
		}
		s.target = s.pet.id
		return s.send(packet{0xa6}.ints(s.pet.id).short(0).ints(0), packet{0x29}.ints(c.ObjectID, s.pet.id, c.PosX, c.PosY, c.PosZ, 0))
	}
	if b[0] == 4 && len(b) == 18 && s.pet.dead && int32(le.Uint32(b[1:])) == s.pet.id {
		s.target = s.pet.id
		return s.send(packet{0xa6}.ints(s.pet.id).short(0))
	}
	if b[0] == 0x37 {
		if len(b) != 3 {
			return errPacket
		}
		if err := s.stopAttack(); err != nil {
			return err
		}
		// The session already discards pending actions on deselection.
		// Notify clients when that actually cancels a spell, just as on movement.
		if len(s.pending) > 0 && (s.pending[0].spell != nil || s.pending[0].heal != nil) {
			if err := s.send(packet{0x49}.ints(c.ObjectID), packet{0x25}); err != nil {
				return err
			}
		}
		s.cancelPendingAction()
		s.target = 0
		return s.send(packet{0x2a}.ints(c.ObjectID, c.PosX, c.PosY, c.PosZ, 0))
	}
	t, _, weapon := s.attributes()
	n := s.visible[s.target]
	var w *attackSkill
	if b[0] == 0x2f {
		if len(b) != 10 {
			return errPacket
		}
		for _, d := range t.skills {
			if d.ID == int32(le.Uint32(b[1:])) {
				_, role := s.fieldRole()
				if d.MagicKind != "1" && d.MagicKind != "2" && s.physicalMuted(now) {
					return fail()
				}
				if role.Flying && d.ID != 327 || role.Strider && d.Attack != nil && d.Attack.physical() || d.disabled {
					return fail()
				}
				if m := s.game.gludio; m != nil && m.bySkill[[2]int32{d.ID, d.DisplayLevel}] != nil {
					return s.summonServitor(now, m.bySkill[[2]int32{d.ID, d.DisplayLevel}])
				}
				if d.ID == 246 {
					return s.engrave(now)
				}
				if d.ID >= 1312 && d.ID <= 1314 {
					return s.useFishing(d, now, rand.IntN)
				}
				if d.ID == 1321 || d.ID == 1322 {
					return s.send(packet{0xd6}.ints(d.ID-1321, int32(t.mp), 0))
				}
				if d.ID == 226 {
					return s.rest(now, &d)
				}
				if d.stance != nil {
					return s.toggleStance(now, d)
				}
				d = t.castDefinition(d)
				if d.ID == 1016 && !s.worldBot {
					return s.castPlayerRevival(now, t, d)
				}
				if d.ID == 1216 || d.ID == 1001 {
					return s.self(now, &d, t)
				}
				w = d.Attack
				if w != nil && w.id == 1151 {
					return s.castCorpseDrain(now, t, n, w)
				}
				if w != nil && enemyMagic(w.id) && (w.id != 1398 || n == nil || !n.monster()) {
					return s.castEnemyMagic(now, t, w)
				}
				if w != nil && fighterSelf(w.id) {
					return s.castFighterSelf(now, t, w)
				}
				if w != nil && w.energyMax > 0 {
					if len(s.pending) > 0 || now.Before(s.ready) || s.mount != 0 || !s.canUsePhysical(now, w) || t.pSpeed <= 0 {
						return fail()
					}
					if err := s.stopAttack(); err != nil {
						return err
					}
					return s.castPhysical(now, nil, t, w)
				}
				if channelMagic(d.ID) || fieldMagic(d.ID) {
					if w == nil || s.actor == nil || len(s.pending) > 0 || now.Before(s.ready) || s.game.geo == nil {
						return fail()
					}
					from := position(c)
					if partyForce(d.ID) {
						if r := s.actor.party.Load(); r == nil || len(r.members) < 2 {
							return fail()
						}
						center = &from
					} else {
						force := s.boosts[5105]
						if battleSymbol(d.ID) {
							force = s.boosts[5104]
						}
						if selfSymbol(d.ID) {
							center = &from
						}
						if center == nil || force.level < forceRequired(d.ID) || !now.Before(force.until) || !selfSymbol(d.ID) && (distance3(from, *center) > float64(w.reach) || !s.game.geo.canSeeTarget(from, *center)) {
							return fail()
						}
					}
					if err := s.stopAttack(); err != nil {
						return err
					}
					return s.castPoint(now, nil, t, w, weapon != 20, *center)
				}
				if (d.ID == 1049 || undeadArea(d.ID) || singleUndead(d.ID)) && (n == nil || n.data.Race != "UNDEAD" || n.health(now, 0) <= 0) {
					return fail()
				}
				if w != nil && !s.seeds.permits(w.id, now) {
					return fail()
				}
				if w != nil && (w.id >= 325 && w.id <= 327 || w.id >= 1325 && w.id <= 1327) {
					return s.castField(now, t, w)
				}
				if w != nil && w.modifier != nil && !s.canCastModifier(now, t, w) {
					return fail()
				}
				if w != nil && (w.aura || summonArea(w.id) || servitorTarget(w.id)) {
					if len(s.pending) > 0 || now.Before(s.ready) || s.game.geo == nil {
						return fail()
					}
					if summonArea(w.id) || servitorTarget(w.id) {
						if !s.pet.servitor() || s.pet.dead || s.companion.hp <= 0 || s.pet.id == 0 {
							return fail()
						}
						if distance3(position(c), s.pet.pos) > float64(w.reach) || !s.game.geo.canSeeTarget(position(c), s.pet.pos) {
							return fail()
						}
					}
					if err := s.stopAttack(); err != nil {
						return err
					}
					return s.cast(now, nil, t, w, weapon != 20)
				}
				if w != nil && w.id == 1324 {
					return s.castAt(now, nil, t, w, knownPeer{})
				}
				if w != nil && w.id == 42 {
					if n == nil || !n.monster() || n.health(now, 0) != 0 || distance2(n.location(), position(c)) >= s.attackLimit(t, n, w) || s.game.geo == nil || !s.game.geo.canSeeTarget(position(c), n.location()) || s.mp < w.cost || now.Before(s.ready) || now.Before(s.skillReuse[w.id]) || len(s.pending) > 0 {
						return fail()
					}
					claim := s.sweepCandidate(n, now)
					if claim == nil {
						return fail()
					}
					if err := s.stopAttack(); err != nil {
						return err
					}
					s.startReuse(w.id, w.rank, now, w.reuse)
					s.ready = now.Add(time.Duration(w.hit) * time.Millisecond)
					s.pending = []impact{{target: n, at: s.ready, spell: w, sweepClaim: claim}}
					loc := n.location()
					return s.send(packet{0x48}.ints(c.ObjectID, n.id, w.id, w.rank, w.hit, w.reuse, c.PosX, c.PosY, c.PosZ, 0, loc.x, loc.y, loc.z))
				}
				if w != nil && (w.selfBuff() || w.heal > 0 || w.cure > 0) {
					if w.selfOnly() {
						return s.castModifier(now, nil, t, w)
					}
					if servitorOne(w.id) && s.target != 0 && s.target == s.pet.id {
						return s.startServitorBoon(now, t, &shieldApproach{servitorID: s.target, spell: w}, false)
					}
					if s.target != c.ObjectID {
						return s.startPeerShield(now, t, w, s.peers[s.target])
					}
					return s.castModifier(now, nil, t, w)
				}
				break
			}
		}
		if w == nil || w.physical() && !s.canUsePhysical(now, w) {
			return fail()
		}
	} else {
		if len(b) != 18 {
			return errPacket
		}
		id := int32(le.Uint32(b[1:]))
		if h, ok := s.postings[id]; ok && b[0] == 4 && b[17] == 0 {
			return s.reclaimPosting(id, h)
		}
		if b[0] == 4 && b[17] == 0 && s.seen[id] != nil {
			if len(s.pending) > 0 {
				return fail()
			}
			if err := s.stopAttack(); err != nil {
				return err
			}
			v := s.seen[id]
			if !s.withinPickupRange(v.point) {
				if next := s.approach(v.point, s.pickupRange(), false, now); next != nil {
					s.picking = id
					return s.send(next, packet{0x25})
				}
				return fail()
			}
			return s.pick(id, now)
		}
		if flag := s.visible[id]; flag != nil && flag.flagClan != 0 {
			return s.attackFlag(flag, now)
		}
		if f, _ := s.fieldRole(); f != nil && id > 0 && (id == f.castle.GateID || f.walls[id].ID != 0) && b[0] == 4 && s.inSiege(f) {
			s.target = id
			return s.send(packet{0xa6}.ints(id).short(0).ints(0))
		}
		if b[0] == 4 && id == c.ObjectID && b[17] == 0 {
			if s.target == id {
				return fail()
			}
			if err := s.stopAttack(); err != nil {
				return err
			}
			s.target = id
			if !s.keepsCastTarget() {
				s.pending = nil
			}
			return s.send(packet{0xa6}.ints(id).short(0).ints(0), packet{0x29}.ints(id, id, c.PosX, c.PosY, c.PosZ, 0))
		}
		if peer, known := s.peers[id]; known && s.seat != nil && s.target == id && b[17] <= 1 {
			return s.startMatchAttack(now, peer, t, nil)
		}
		if wolf := s.deadWolf(id); b[0] == 4 && b[17] == 0 && wolf.valid(s, now) {
			if err := s.stopAttack(); err != nil {
				return err
			}
			s.target = id
			return s.send(packet{0xa6}.ints(id).short(0).ints(0), packet{0x29}.ints(c.ObjectID, id, c.PosX, c.PosY, c.PosZ, 0), packet{14}.ints(id, 2, 9, 0, 10, wolf.body.maxHP))
		}
		if peer, known := s.peers[id]; known && b[0] == 4 && b[17] == 0 {
			return s.selectPeer(peer)
		}
		n = s.visible[id]
		if n == nil || n.data == nil || n.data.Type == "EffectPoint" || b[17] > 1 {
			return fail()
		}
		if s.target != id {
			if err := s.stopAttack(); err != nil {
				return err
			}
			s.target = id
			if !s.keepsCastTarget() {
				s.pending = nil
			}
			var delta int32
			if n.monster() {
				delta = t.level - n.data.Level
			}
			out := []packet{packet{0xa6}.ints(id).short(uint16(delta)).ints(0), packet{0x29}.ints(c.ObjectID, id, c.PosX, c.PosY, c.PosZ, 0)}
			if n.monster() {
				out = append(out, status(n, n.health(now, 0)))
			}
			return s.send(out...)
		}
	}
	if peer, known := s.peers[s.target]; known && w != nil {
		return s.startMatchAttack(now, peer, t, w)
	}
	if s.mount != 0 && w == nil && n.monster() {
		return fail()
	}
	if b[0] == 4 && !n.monster() {
		return s.interact(n, now)
	}
	return s.attackOrFollow(now, n, t, weapon, w)
}
func (s *play) begin(now time.Time, n *npc, t template, weapon int32, w *attackSkill) error {
	return s.beginWithRoll(now, n, t, weapon, w, s.combatRandom())
}
func (s *play) combatRandom() func(int32) int32 {
	if s.combatRoll != nil {
		return s.combatRoll
	}
	return rand.Int32N
}
func (s *play) beginWithRoll(now time.Time, n *npc, t template, weapon int32, w *attackSkill, roll func(int32) int32) error {
	c := s.selected
	fail := func() error { return s.send(packet{0x25}) }
	if n == nil || !n.monster() || n.health(now, 0) == 0 || now.Before(s.ready) || len(s.pending) > 0 || len(s.move.path) > 0 {
		return fail()
	}
	if w == nil && t.fishingRod {
		if err := s.stopAttack(); err != nil {
			return err
		}
		return s.send(packet{0x64}.ints(1472, 0), packet{37})
	}
	limit := s.attackLimit(t, n, w)
	loc := n.location()
	distance := distance2(loc, position(c))
	if distance > limit || s.game.geo == nil || !s.game.geo.canSeeTarget(position(c), loc) {
		slog.Debug("CT0 attack blocked", "from", position(c), "target", loc, "distance", distance, "reach", limit, "reason", "range or line of sight")
		if err := s.stopAttack(); err != nil {
			return err
		}
		return fail()
	}
	if weapon == 20 {
		t.spread = 5 + int32(math.Sqrt(float64(t.level)))
	}
	if w != nil {
		if err := s.stopAttack(); err != nil {
			return err
		}
		if w.physical() || w.id == 254 {
			return s.castPhysical(now, n, t, w)
		}
		if w.modifier != nil {
			return s.castModifier(now, n, t, w)
		}
		return s.cast(now, n, t, w, weapon != 20)
	}
	// CT0 Creature.doAttack turns after line of sight, before canUseRangeWeapon.
	c.Heading = combatHeading(position(c), loc)
	for _, item := range s.bag() {
		if item.EquippedSlot != 7 || !item.def.bow {
			continue
		}
		if ok, err := s.prepareBow(now, item, t.pSpeed, roll); err != nil || !ok {
			return err
		}
		break
	}
	if s.auto == nil {
		s.auto = n
		if err := s.send(packet{0x2b}.ints(s.selected.ObjectID)); err != nil {
			return err
		}
	}
	return s.strike(now, n, t, roll)
}
