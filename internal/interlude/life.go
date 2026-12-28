// CT0 CreatureStatus, Formulas.calcHpRegen/calcMpRegen, PlayerStat,
// Heal and ManaDamOverTime. See NOTICE.
package interlude

import (
	"math"
	"time"
)

const regenPeriod = 3 * time.Second

type life struct {
	fishingSession      *angling
	fishCharged         bool
	pet                 petView
	petControl          int32
	sitting             bool
	relax               *skillDefinition
	relaxTick, zoneNext time.Time
	stances             []activeStance
	shieldWalk          *shieldApproach
	peers               map[int32]knownPeer
	journal
	timestamps   map[int32]skillStamp
	pathCounters [2]int32
	skillReuse   map[int32]time.Time
	learned      []skillDefinition
	npcMenu
	shots        shots
	followCheck  time.Time
	bowOffset    int32
	bowRepath    time.Time
	bowPursuit   bool // Valid only while closingOn is set. Waiting for reuse is not pursuit.
	destination  point
	closingOn    *npc
	closingSpell *attackSkill
	tutorialState
	potion                  potionEffect
	boosts                  map[int32]herbEffect
	picking                 int32
	actor                   *participant
	entered, regen, cryTick time.Time
	health, mpPart          float64
	cry                     *skillDefinition
	seen                    map[int32]*pile
}

func (t template) atXP(xp int64) template {
	t.level = 1
	if t.curve != nil {
		for i := 2; i < t.curve.Max && t.curve.ToLevel[i] <= xp; i++ {
			g, ok := t.gains[i]
			if !ok {
				break
			}
			t.level = int32(i)
			t.hp = math.Trunc(float64(g.HP) * t.mods.conAt(t.con))
			t.mp = math.Trunc(float64(g.MP) * factor(&t.mods.men, t.men))
			t.cp = math.Trunc(float64(g.CP) * t.mods.conAt(t.con))
		}
	}
	return t
}
func (s *play) base() template {
	t := s.game.classes[s.selected.ClassID].atXP(s.selected.Xp)
	if len(s.learned) == 0 {
		return t
	}
	return s.withTraining(t)
}
func (s *play) attributes() (template, int32, int32) {
	t := s.base()
	t.night = gameMinutes(s.game.reference, time.Now()) < 360
	t.stances = s.stances
	t.boosts = s.boosts
	if s.cry != nil {
		t.soul = s.cry.Bonus
	}
	return s.bag().attributes(t)
}
func (s *play) info() packet {
	t, load, weapon := s.attributes()
	return t.playerInfo(*s.selected, s.bag(), int32(math.Round(s.health)), s.mp, load, weapon)
}
func (s *play) enter() {
	t := s.base()
	s.life = life{actor: &participant{id: s.selected.ObjectID, owner: s.user, name: s.selected.Name, profession: s.selected.ClassID}, entered: time.Now(), health: t.hp}
	s.actor.here.Store(&presence{position(s.selected), t.level})
	s.joinChat()
	s.mp = int32(t.mp)
}
func (s *play) leave() {
	s.fishingSession = nil
	s.stopAnimations()
	if s.actor != nil {
		s.actor.publishView(nil)
		s.actor.here.Store(nil)
		s.game.mu.Lock()
		delete(s.game.chat, s.actor)
		s.game.mu.Unlock()
		s.social = social{}
	}
	s.life = life{}
}
func (s *play) vitals() packet {
	return packet{14}.ints(s.selected.ObjectID, 2, 9, int32(math.Round(s.health)), 11, s.mp)
}
func (s *play) setMana(v float64) {
	v = max(0, v)
	s.mp = int32(v)
	s.mpPart = v - float64(s.mp)
}
func (s *play) expireBoosts(now time.Time) bool {
	changed := false
	for id, h := range s.boosts {
		if !now.Before(h.until) {
			delete(s.boosts, id)
			changed = true
		}
	}
	return changed
}

func (s *play) updateLife(now time.Time) error {
	if s.health <= 0 {
		return nil
	}
	if err := s.zoneTick(now); err != nil || s.health <= 0 {
		return err
	}
	// Stance upkeep uses the pre-award level. Reuse the class caps
	// unless this tick delivers new progress.
	t := s.game.classes[s.selected.ClassID].atXP(s.selected.Xp)
	oldLevel := t.level
	if s.tickDots(now) {
		if err := s.send(s.vitals()); err != nil {
			return err
		}
	}
	changed := s.expireBoosts(now)
	if s.actor != nil {
		amount, cure := s.actor.shields.takeHealing()
		if s.curePoison(cure) {
			changed = true
		}
		if amount > 0 {
			t, _, _ := s.attributes()
			s.health = min(t.hp, s.health+amount)
			if err := s.send(s.vitals()); err != nil {
				return err
			}
		}
		launches, deliveries := s.actor.shields.take()
		if len(launches) > 0 {
			if err := s.send(launches...); err != nil {
				return err
			}
		}
		for _, incoming := range deliveries {
			if !now.Before(incoming.until) {
				continue
			}
			if target := monsterDotSpecs[incoming.id].target; target != "AREA" && target != "AURA" {
				if err := s.send(packet{0x76}.ints(incoming.from, incoming.id, incoming.level, 1, s.selected.ObjectID)); err != nil {
					return err
				}
			}
			if s.applyModifier(now, incoming.herbEffect) {
				if msgs := s.controlPackets(incoming.group); len(msgs) > 0 {
					if err := s.send(msgs...); err != nil {
						return err
					}
				}
				changed = true
			}
		}
	}
	oldMP := s.mp
	if lost := s.tickStances(now, oldLevel); lost > 0 {
		changed = true
		for range lost {
			if err := s.send(packet{0x64}.ints(140, 0)); err != nil {
				return err
			}
		}
	}
	if changed {
		if err := s.send(s.effects(now)); err != nil {
			return err
		}
	}
	if v := s.actor.progress.Load(); v != nil && (v.Xp > s.selected.Xp || v.Sp > s.selected.Sp) {
		s.selected.Xp, s.selected.Sp = v.Xp, v.Sp
		t = s.game.classes[s.selected.ClassID].atXP(v.Xp)
		changed = true
	}
	pos := presence{position(s.selected), t.level}
	if old := s.actor.here.Load(); old == nil || *old != pos {
		s.actor.here.Store(&pos)
	}
	oldHP := int32(math.Round(s.health))
	s.healOverTime(now, t.hp)
	bonus := s.relaxBonus(now, t.hp)
	if d := s.cry; d != nil {
		for !now.Before(s.cryTick) {
			charge := d.Drain * float64(float32(d.Period.Milliseconds())/1000)
			if charge > float64(s.mp)+s.mpPart {
				s.cry = nil
				changed = true
				break
			}
			s.setMana(float64(s.mp) + s.mpPart - charge)
			s.cryTick = s.cryTick.Add(d.Period)
		}
	}
	if s.health >= t.hp && float64(s.mp) >= t.mp {
		s.regen = time.Time{}
	} else if s.regen.IsZero() {
		s.regen = now.Add(regenPeriod)
	} else if !now.Before(s.regen) {
		// Read current armor and learned MP passives only when regeneration is due.
		t, _, _ = s.attributes()
		g := t.gains[int(t.level)]
		level := float64(t.level+89) / 100
		mult := 1.1
		if s.sitting {
			mult = 1.5
		}
		if len(s.move.path) > 0 {
			mult = 1
			if !s.walking {
				mult = 0.7
			}
		}
		for !now.Before(s.regen) {
			s.health = min(t.hp, s.health+max(1, g.HPRegen*level*t.mods.conAt(t.con)+bonus)*mult)
			s.setMana(min(t.mp, float64(s.mp)+s.mpPart+max(1, g.MPRegen*level*factor(&t.mods.men, t.men))*mult*t.mpFactor))
			s.regen = s.regen.Add(regenPeriod)
		}
	}
	if oldLevel != t.level {
		return s.send(s.info(), t.skillList())
	}
	if changed {
		return s.send(s.info())
	}
	if oldHP != int32(math.Round(s.health)) || oldMP != s.mp {
		return s.send(s.vitals())
	}
	return nil
}
func (s *play) self(now time.Time, d *skillDefinition, t template) error {
	if s.actor == nil || s.health <= 0 || len(s.pending) > 0 || now.Before(s.ready) {
		return s.send(packet{37})
	}
	c := s.selected
	if d.ID == 1001 && s.cry != nil {
		s.cry = nil
		return s.send(s.info())
	}
	if d.Initial+d.Cost > s.mp || d.ID == 1216 && now.Before(s.skillReuse[d.ID]) {
		return s.send(packet{37})
	}
	if err := s.stopAttack(); err != nil {
		return err
	}
	var hit, reuse int32
	s.mp -= d.Initial
	if d.ID == 1216 {
		hit, _ = s.magicCharge(int32(float64(d.Hit) * 333 / float64(t.mSpeed)))
		reuse = int32(float32(d.Delay) * 333 / float32(t.mSpeed))
		s.startReuse(d.ID, d.DisplayLevel, now, reuse)
		s.ready = now.Add(time.Duration(hit) * time.Millisecond)
		s.pending = []impact{{at: s.ready, heal: d, charged: s.shots.loaded[2] != 0}}
	} else {
		s.cry = d
		s.cryTick = now.Add(d.Period)
	}
	msg := packet{0x48}.ints(c.ObjectID, c.ObjectID, d.ID, d.DisplayLevel, hit, reuse, c.PosX, c.PosY, c.PosZ, 0, c.PosX, c.PosY, c.PosZ)
	if d.ID == 1001 {
		return s.send(msg, packet{0x76}.ints(c.ObjectID, d.ID, d.DisplayLevel, 1, c.ObjectID), s.info())
	}
	return s.send(msg, s.mana())
}

func (s *play) startReuse(id, rank int32, now time.Time, ms int32) {
	if s.skillReuse == nil {
		s.skillReuse = make(map[int32]time.Time)
	}
	end := now.Add(time.Duration(ms) * time.Millisecond)
	s.skillReuse[id] = end
	// Creature: only long casts enter the persistent timestamp list.
	if ms > 1000 {
		if s.timestamps == nil {
			s.timestamps = make(map[int32]skillStamp)
		}
		s.timestamps[id] = skillStamp{id, rank, ms, end.UnixMilli()}
	} else {
		delete(s.timestamps, id)
	}
}
