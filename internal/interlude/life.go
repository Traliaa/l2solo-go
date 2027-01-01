// CT0 CreatureStatus, Formulas.calcHpRegen/calcMpRegen, PlayerStat,
// Heal and ManaDamOverTime. See NOTICE.
package interlude

import (
	"math"
	"time"
)

const regenPeriod = 3 * time.Second

type life struct {
	macroRevision   int32
	tombView        *tombRoom
	tombAffliction  tombAffliction
	tombDoorOpen    [6]bool
	trial           trialClock
	fieldCP         float64
	vitalsReady     bool
	sweepWarn       time.Time
	gmPending       *gmProposal
	reviveOffer     bool
	blessingRequest uint32
	partyOffer      *partyRaise
	visualLevel     int32
	paceWalk        bool
	huntWatch       huntWatch
	pathKills       []*knightPathCredit
	trialKills      []*trialKill
	hero            bool
	arenaStatus     string
	retailState
	seeds                 seedWindows
	sparePeers            map[int32]knownPeer
	companion             siegeCompanion
	summonSpawnUntil      time.Time
	pausedServitors       map[[2]int32]savedSkill
	nextPosting           int32
	postings              map[int32]hiredGuard
	woundedUntil          time.Time
	swamp                 bool
	trapNext              time.Time
	wallHealth            map[int32]int32
	mount                 int32
	battlefield           *NobleField
	baseClass, activeSlot int32
	choice                destinyChoice
	unicornAt             time.Time
	cpPotionReady         time.Time
	preservedOnDeath      bool
	energy                chargeState
	raidPenalty           int32
	recoveryReady         time.Time
	seat                  *matchSeat
	matchCP               int32
	enchantObject         int32
	crystalReady          time.Time
	bugbears              time.Time
	workshopState
	fishingSession      *angling
	fishCharged         bool
	pet                 petView
	petControl          int32
	dragonTarget        *npc
	dragonReady         time.Time
	sitting             bool
	relax               *skillDefinition
	relaxTick, zoneNext time.Time
	stances             []activeStance
	shieldWalk          *shieldApproach
	peers               map[int32]knownPeer
	journal
	whisperWeapon, soulUsed int32
	timestamps              map[int32]skillStamp
	pathCounters            [2]int32
	skillReuse              map[int32]time.Time
	learned                 []skillDefinition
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
	return s.baseAtXP(s.selected.Xp)
}
func (s *play) baseAtXP(xp int64) template {
	t := s.game.classes[s.selected.ClassID].atXP(xp)
	if s.activeSlot > 0 {
		t.race = s.game.classes[s.baseClass].race
		t.originalClass = s.baseClass
	}
	if s.journal[247] == -1 {
		t.noble = 1
		if s.hero && s.activeSlot == 0 {
			t.hero = 1
		}
		t.skills = append(t.skills[:len(t.skills):len(t.skills)], s.game.nobleSkills...)
	}
	if s.game.relic != nil && s.actor != nil && s.actor.clan.leader && s.actor.clan.rank >= 4 {
		t.skills = append(t.skills[:len(t.skills):len(t.skills)], skillDefinition{ID: 246, DisplayID: 246, DisplayLevel: 1})
	}
	if len(s.learned) > 0 {
		t = s.withTraining(t)
	}
	gear := s.bag()
	t.formalWear = gear.dressed()
	t = gear.applyWeaponVitals(t)
	t.chantCaps(s.boosts)
	return t
}
func (s *play) attributes() (template, int32, int32) {
	return s.attributesFrom(s.base())
}
func (s *play) attributesFrom(t template) (template, int32, int32) {
	t.pass.currentHP = s.health
	t.pass.lowHP = t.hp > 0 && s.health*100 <= 30*t.hp
	t.pass.moving = len(s.move.path) > 0
	t.pass.running = t.pass.moving && !s.walking
	t.pass.resting = s.sitting
	t.night = gameMinutes(s.game.reference, time.Now()) < 360
	t.stances = s.stances
	t.boosts = s.boosts
	if s.cry != nil {
		t.soul = s.cry.Bonus
	}
	t, load, weapon := s.bag().attributes(t)
	_, r := s.fieldRole()
	if s.boosts[327].id != 0 && r.Flying {
		t.pDef += 7000
		t.defence += 7000
		t.mDef += 6000
	}
	if siegeGuard(s.boosts) {
		if s.boosts[1326].id != 0 {
			t.pDef += 3000
			t.defence += 3000
		} else {
			t.mDef += 4500
		}
		t.cp = math.Floor(t.cp * .8)
	}
	t.accuracy += int32(s.powerStat(4700, "accCombat", 0))
	s.applyRaidPenalty(&t)
	if !s.tombAffliction.until[0].IsZero() {
		t.defence *= .77
		t.pDef = int32(t.defence)
	}
	if !s.tombAffliction.until[1].IsZero() {
		t.attack *= .77
		t.pAtk = int32(float64(t.pAtk) * .77)
	}
	if s.boosts[342].id == 342 {
		t.cp = math.Floor(t.cp * .1)
	}
	if s.boosts[441].id == 441 {
		t.defence *= .2
		t.pDef = int32(t.defence)
	}
	if s.swamp {
		t.run = max(1, t.run/5)
		t.walk = max(1, t.walk/5)
	}
	if s.actor != nil {
		t.mount = s.mount
		t.clanID = s.actor.clan.id
		t.allyID, t.allyCrest = s.actor.allyID.snapshot()
		if s.actor.clan.leader {
			t.relation = 0x40
		}
		if s.battlefield != nil && s.battlefield.castle.Attackers[t.clanID] {
			t.relation |= 0x180
		} else if s.battlefield != nil && s.battlefield.castle.Defenders[t.clanID] {
			t.relation |= 0x80
		}
	}
	return t, load, weapon
}
func (s *play) info() packet {
	t, load, weapon := s.attributes()
	var store, craft byte
	if s.stall != nil {
		store = 5
	} else if s.store != nil {
		store = s.store.mode
	}
	if s.craftRank() > 0 {
		craft = 1
	}
	t.currentCP = s.currentNobleCP(t)
	return t.playerInfo(*s.selected, s.bag(), int32(math.Round(s.health)), s.mp, load, weapon, store, craft, s.actor.roomFlag())
}
func (s *play) enter() {
	t := s.base()
	s.life = life{visualLevel: t.level, actor: &participant{world: &s.game.visibility, questDwarf: t.race == 4, questRadius: int(t.radius[s.selected.Sex]), mapBot: s.worldBot || s.localMapBot, id: s.selected.ObjectID, owner: s.user, name: s.selected.Name, profession: s.selected.ClassID}, entered: time.Now(), health: t.hp}
	if !s.worldBot && !s.localMapBot {
		s.actor.gmRequests = make(chan gmRequest)
		s.actor.goods = make(chan goodsRequest)
	}
	s.actor.here.Store(&presence{position(s.selected), t.level})
	s.joinChat()
	s.botBook = nil
	s.mp = int32(t.mp)
}
func (s *play) leave() {
	s.trialKills = nil
	if s.qaPilot {
		s.qaCrystal = qaCrystalRun{}
		s.qaPair = qaPairState{}
	}
	s.digUntil = time.Time{}
	s.endHiding()
	s.endGuide()
	if s.forestActive {
		s.leaveForest()
	}
	if s.career != nil {
		s.pausePetEffects()
		s.parkWolf()
		s.detachDuelPet()
		s.game.duels.mu.Lock()
		s.clearCareer(0)
		s.game.duels.mu.Unlock()
		s.career = nil
	}
	s.fishingSession = nil
	s.stopAnimations()
	if s.actor != nil {
		if s.mount == 12621 {
			s.landMount()
		}
		s.game.visibility.publish(s.actor, nil)
		s.actor.meat.Store(nil)
		s.actor.here.Store(nil)
		if s.game.sepulcherEntry.stage != nil {
			s.actor.tombMove.Lock()
			if s.actor.tombMoving {
				s.move = motion{}
			}
			s.actor.tombMove.Unlock()
		}
		s.game.mu.Lock()
		s.actor.cancelTrade()
		s.game.endMatchLocked(s.actor, s.actor.match.Load())
		s.actor.request = practiceRequest{}
		s.game.partyGuard.Lock()
		s.game.dropPartyMember(s.actor, true)
		s.game.partyGuard.Unlock()
		clearAllyInvite(s.actor)
		delete(s.game.chat, s.actor)
		s.game.mu.Unlock()
		s.social = social{}
	}
	s.life = life{}
}
func (s *play) vitals() packet {
	return packet{14}.ints(s.selected.ObjectID, 2, 9, int32(math.Round(s.health)), 11, s.mp)
}

// CT0 Formulas.calcMpRegen floors the base before stat modifiers.
// Equipment and Focus Mind add to regMp before the movement multiplier.
func (t template) manaRegen(base, power, movement float64) float64 {
	return (max(1, base)*power*t.mpFactor + t.pass.mpRegen + t.setRegen) * movement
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
			s.limitAfterChant(id)
			changed = true
		}
	}
	return changed
}

func (s *play) updateLife(now time.Time) error {
	if s.actor != nil && s.actor.pkChanged.Swap(false) {
		if err := s.refreshPK(); err != nil {
			return err
		}
	}
	if s.health <= 0 {
		if s.actor != nil {
			_, deliveries := s.actor.shields.take()
			for _, d := range deliveries {
				if d.petHeal != nil {
					if err := s.applyPartyPetHeal(*d.petHeal, now); err != nil {
						return err
					}
				}
			}
		}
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
		amount, cure, bleed, cast := s.actor.shields.takeWitnessHealing()
		if s.cureSlot("BLEEDING", bleed) {
			changed = true
		}
		if s.curePoison(cure) {
			changed = true
		}
		if amount > 0 && !s.blocksInstantRecovery(now) {
			t, _, _ := s.attributes()
			before := s.health
			s.health = s.recoverHP(t.hp, s.healAmount(amount))
			if cast != nil {
				s.confirmWitness(cast, now, before, s.health, t.hp)
			}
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
			if incoming.petHeal != nil {
				if err := s.applyPartyPetHeal(*incoming.petHeal, now); err != nil {
					return err
				}
				continue
			}
			if incoming.recharge != nil {
				before := float64(s.mp) + s.mpPart
				if err := s.receiveRecharge(incoming.recharge, now); err != nil {
					return err
				}
				if incoming.witness != nil {
					caps, _, _ := s.attributes()
					s.confirmWitness(incoming.witness, now, before, float64(s.mp)+s.mpPart, caps.mp)
				}
				continue
			}
			if incoming.hit != nil {
				hit, err := s.resolvePlayerImpact(*incoming.hit, now)
				if err != nil {
					return err
				}
				if s.health <= 0 {
					return nil
				}
				changed = changed || hit
				continue
			}
			if incoming.gate != nil {
				if s.acceptsCall(incoming.gate, now) {
					if err := s.travelNear(incoming.gate.at, 0); err != nil {
						return err
					}
				}
				continue
			}
			if incoming.mirage != 0 {
				if s.target == incoming.mirage && !s.invincible(now) {
					if err := s.applyControl(controlHit{cancel: true}, nil); err != nil {
						return err
					}
				}
				continue
			}
			if incoming.balance != nil {
				if err := s.applyShare(*incoming.balance); err != nil {
					return err
				}
				changed = true
				continue
			}
			if incoming.restore != 0 {
				s.restoreChant(incoming.restore, now)
				changed = true
				continue
			}
			if !now.Before(incoming.until) {
				continue
			}
			if target := monsterDotSpecs[incoming.id].target; !incoming.announced && target != "AREA" && target != "AURA" {
				if err := s.send(packet{0x76}.ints(incoming.from, incoming.id, incoming.level, 1, s.selected.ObjectID)); err != nil {
					return err
				}
			}
			if incoming.group == "SUMMON_CURE" && s.game.gludio != nil {
				if w := s.game.gludio.powerIndex[[2]int32{incoming.id, incoming.level}]; w != nil {
					s.companionCure(w)
					changed = true
				}
				continue
			}
			if s.applyModifier(now, incoming.herbEffect) {
				s.chantVitals(incoming.id)
				if msgs := s.controlPackets(incoming.group); len(msgs) > 0 {
					if err := s.send(msgs...); err != nil {
						return err
					}
				}
				changed = true
			}
		}
	}
	oldCP := int32(s.fieldCP)
	oldMP := s.mp
	oldHP := int32(math.Round(s.health))
	lost, hpLost := s.tickStances(now, oldLevel)
	if lost+hpLost > 0 {
		for range hpLost {
			if err := s.send(packet{0x64}.ints(610, 0)); err != nil {
				return err
			}
		}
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
	t.skills = s.learned
	t = s.bag().applyWeaponVitals(t)
	t.chantCaps(s.boosts)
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
	field := s.vitalsReady && s.seat == nil
	if s.health >= t.hp && float64(s.mp) >= t.mp && (!field || s.fieldCP >= float64(s.recoverableCP(t))) {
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
			// PlayerStatus.doRegeneration and Formulas.calcCpRegen, x1.
			if field && s.fieldCP < float64(s.recoverableCP(t)) {
				s.fieldCP = min(t.cp, s.fieldCP+max(1, g.CPRegen*level*t.mods.conAt(t.con))*mult)
			}
			s.health = s.recoverHP(t.hp, (max(1, g.HPRegen*level*t.mods.conAt(t.con)+bonus)*t.regenHPFactor()+t.pass.hpRegen)*mult)
			s.setMana(min(t.mp, float64(s.mp)+s.mpPart+t.manaRegen(g.MPRegen*(level*factor(&t.mods.men, t.men)), s.powerStat(4702, "regMp", 1), mult)))
			s.regen = s.regen.Add(regenPeriod)
		}
	}
	// Quest awards can update selected.Xp before this tick. Compare with
	// the level at entry or the last completed update, not just oldLevel.
	previous := s.visualLevel
	s.visualLevel = t.level
	if previous > 0 && t.level > previous && s.health > 0 {
		caps, _, _ := s.attributes()
		s.health = s.recoverHP(caps.hp, caps.hp)
		s.setMana(caps.mp)
		changed = true
	}
	if previous > 0 && t.level > previous && !s.actor.mapBot {
		msg := packet{0x2d}.ints(s.selected.ObjectID, 15)
		if err := s.send(s.info(), s.base().skillList(), msg); err != nil {
			return err
		}
		s.queueVisual(msg, nil, nil, nil)
		return nil
	}
	if oldLevel != t.level {
		return s.send(s.info(), s.base().skillList())
	}
	if changed || oldCP != int32(s.fieldCP) {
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
	return s.send(msg, packet{0x76}.ints(c.ObjectID, d.ID, d.DisplayLevel, 1, c.ObjectID), s.mana())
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
