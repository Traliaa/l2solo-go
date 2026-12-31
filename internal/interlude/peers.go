// CT0 World, Player.setTarget, CharInfo and target packets. See NOTICE.
package interlude

// Only the owning session writes player state. The public snapshot contains
// neither account data nor references to mutable inventory or session fields.
type peerLook struct {
	store                                            *privateStore
	clanID, allyID, allyCrest, relation, mount       int32
	noble, hero                                      byte
	originalClass                                    int32
	glow                                             byte
	shop                                             *workshop
	title                                            string
	match                                            byte
	name                                             string
	race, sex, class, hair, color, face              int32
	gear                                             [12]int32
	run, walk, swimRun, swimWalk, pSpeed, mSpeed, cp int32
	speed, attackSpeed, radius, height               float64
	walking                                          bool
}
type peerView struct {
	referralReady                 bool // AI only; never included in the public packet.
	guildVolunteer                bool // AI-only readiness, never serialized
	guideProtectionEnd            int64
	siegeBlocksRaise              bool
	knowsRecharge                 bool
	farmProtected                 bool
	farmExpiry                    [4]int64
	balance                       lifeShare
	stock                         *stockBook
	maxLoad                       int32
	partyAttackUp, partyDefenceUp bool
	partyBuffs                    uint8        // AI-only effect groups, never serialized
	poison, bleeding              partyAilment // AI-only CT0 dispel slots
	forceEnd                      int64
	forceID                       int32
	leaderTarget                  *npc // Private AI observation, never serialized.
	assistTarget                  *npc
	monsterTarget                 *npc
	partyMP, partyMax             int32
	bowGuard                      bool
	bowDeflect                    float64
	cancelVulnerability           int32
	traits                        professionTraits
	blockRate                     float64
	blockAngle, blockDef          int32
	seat                          *matchSeat
	defence                       float64
	evasion, currentCP            int32
	shopMP, shopMax               int32
	companion                     *participant
	mp, maxMP                     int32
	petControl                    int32
	wolf                          *wolfBody
	petDead                       bool
	petGear                       [2]int32
	pet                           petView
	generation                    uint64
	level, con, men, intel, mDef  int32
	peerLook
	point
	heading, hp, maxHP, target int32
	dead, moving, blessing     bool
	dest                       point
}
type knownPeer struct {
	actor *participant
	view  *peerView
}

func (s *play) publishPeer() {
	c := s.selected
	t, _, _ := s.attributes()
	v := peerView{maxLoad: t.maxLoad, traits: t.traits, mp: s.mp, maxMP: int32(t.mp), petDead: s.pet.dead || s.petDead(), partyMP: s.mp, partyMax: int32(t.mp), bowGuard: siegeGuard(s.boosts), seat: s.seat, defence: t.defence, evasion: t.evasion, currentCP: s.currentNobleCP(t), pet: s.pet, level: t.level, con: t.con, men: t.men, intel: t.intel, mDef: t.mDef, point: position(c), heading: c.Heading, hp: int32(s.health), maxHP: int32(t.hp), dead: s.health <= 0, blessing: s.reviveOffer,
		peerLook: peerLook{match: s.actor.roomFlag(), clanID: t.clanID, allyID: t.allyID, allyCrest: t.allyCrest, relation: t.relation, mount: t.mount, noble: t.noble, hero: t.hero, originalClass: t.originalClass, name: c.Name, race: t.race, sex: c.Sex, class: c.ClassID, hair: c.Hair, color: c.Color, face: c.Face,
			run: t.run, walk: t.walk, swimRun: t.swimRun, swimWalk: t.swimWalk, pSpeed: t.pSpeed, mSpeed: t.mSpeed, cp: int32(t.cp),
			speed: t.mods.dexAt(t.dex), attackSpeed: t.atkSpeedRatio, radius: t.radius[c.Sex], height: t.height[c.Sex], walking: s.walking}}
	if s.actor.roster() != nil {
		v.balance = s.currentShare(t, s.commandTime())
	}
	if len(s.pending) > 0 {
		if ch := s.pending[0].channel; ch != nil && ch.paid && partyForce(ch.w.id) {
			v.forceID = ch.w.id
			v.forceEnd = ch.end.UnixNano()
		}
	}
	v.siegeBlocksRaise = v.dead && s.siegeBlocksRaise()
	v.knowsRecharge = t.knowsRecharge()
	v.bowDeflect = s.boosts[112].amount
	if s.boosts[327].id != 0 {
		v.cancelVulnerability = -100
	} else if v.bowGuard {
		v.cancelVulnerability = -80
	}
	v.cancelVulnerability += t.traits.cancel
	if s.store != nil && !v.dead {
		v.store = s.store
	}
	if s.stall != nil && !v.dead {
		v.shop = s.stall
		v.stock = s.bazaar.stock
		v.title = s.title
		v.shopMP = s.mp
		v.shopMax = int32(t.mp)
	}
	v.petGear = s.companion.gear.gear()
	if s.career != nil {
		s.publishPetTarget(&v)
		v.petGear = s.career.pet.bag.gear()
		v.wolf = s.career.pet.body
		v.petControl = s.petControl
	}
	var slots [17]int32
	for _, item := range s.bag() {
		if item.EquippedSlot >= 0 && item.EquippedSlot < int32(len(slots)) {
			slots[item.EquippedSlot] = item.ItemID
			if item.EquippedSlot == 8 && item.def.isShield() {
				v.blockRate, v.blockDef, v.blockAngle = t.blockStats(&item.def)
			}
			if item.EquippedSlot == 7 {
				v.glow = byte(item.EnchantLevel)
			}
		}
	}
	for i, slot := range [...]int{0, 6, 7, 8, 9, 10, 11, 12, 13, 7, 15, 16} {
		v.gear[i] = slots[slot]
	}
	if n := len(s.move.path); n > 0 {
		v.moving = true
		v.dest = s.move.path[n-1]
	}
	if !s.actor.mapBot && !v.dead && s.actor.roster() != nil {
		if n := s.auto; n != nil && s.visible[n.id] == n {
			v.assistTarget = n
		}
		for _, h := range s.pending {
			if n := h.target; n != nil && s.visible[n.id] == n {
				v.assistTarget = n
				break
			}
		}
	}
	if r := s.actor.roster(); r != nil && !v.dead && r.members[0] == s.actor {
		v.leaderTarget = s.visible[s.target]
	}
	if _, ok := s.peers[s.target]; ok && !v.dead {
		v.target = s.target
	} else if s.writes != nil && s.writes.solo != nil && !v.dead {
		if n := s.writes.solo.target; n != nil && n.id == s.target && s.visible[s.target] == n {
			v.monsterTarget = n
			v.target = n.id
		}
	}
	if h, ok := s.boosts[guideBlessingID]; ok {
		v.guideProtectionEnd = h.until.UnixNano()
	}
	v.farmProtected = s.invincible(s.commandTime())
	for _, effect := range s.boosts {
		v.partyBuffs |= bartzBuffBit(effect.group)
		if farmDebuff(effect.id) {
			v.farmExpiry[effect.id-5196] = effect.until.UnixNano()
		}
		switch effect.group {
		case "POISON":
			v.poison.observe(effect)
		case "BLEEDING":
			v.bleeding.observe(effect)
		case "PA_UP":
			v.partyAttackUp = true
		case "PD_UP":
			v.partyDefenceUp = true
		}
	}
	if s.worldBot && s.game.bartzGuildRecruitEnabled() {
		at := s.commandTime()
		v.guildVolunteer = s.actor.roster() == nil && s.bartzClanFree(at) && !at.Before(s.woundedUntil) && s.closingSpell == nil && s.shieldWalk == nil
	}
	if s.worldBot && s.game.bartzReferralEnabled() {
		v.referralReady = s.actor.roster() == nil && s.referralHunter(s.commandTime())
	}
	if old := s.actor.view.Load(); old != nil {
		v.generation = old.generation
		// A fast resurrection can occur between two ticks of the observer.
		if old.dead && !v.dead {
			v.generation++
		}
		if *old == v {
			return
		}
	}
	s.game.visibility.publish(s.actor, &v)
}

func (v *peerView) info(id int32) packet {
	base := v.class
	if v.originalClass != 0 {
		base = v.originalClass
	}
	p := packet{3}.ints(v.x, v.y, v.z, 0, id).text(v.name).ints(v.race, v.sex, base)
	// Public display IDs and augmentation slots only.
	p = p.ints(v.gear[:]...).zero(12*4).ints(0, 0, v.mSpeed, v.pSpeed, 0, 0)
	fr, fw := flySpeeds(v.mount, v.run, v.walk)
	p = p.ints(v.run, v.walk, v.swimRun, v.swimWalk, 0, 0, fr, fw).doubles(v.speed, v.attackSpeed, v.radius, v.height)
	p = p.ints(v.hair, v.color, v.face).text("").ints(v.clanID, 0, v.allyID, v.allyCrest, v.relation)
	run, dead := byte(1), byte(0)
	if v.walking {
		run = 0
	}
	if v.dead {
		dead = 1
	}
	stand, store := byte(1), byte(0)
	if v.shop != nil {
		stand, store = 0, 5
	} else if v.store != nil {
		stand, store = 0, v.store.mode
	}
	p = p.bytes(stand, run, 0, dead, 0, mountKind(v.mount), store).zero(2).bytes(v.match).zero(4 + 1 + 2)
	p = p.ints(v.class, v.cp, v.currentCP).bytes(v.glow).zero(1+4).bytes(v.noble, v.hero, 0).zero(12)
	return p.ints(0xffffff, v.heading, 0, 0, 0xffff77, 0)
}

// All these CT0 packets contain an opcode followed by 32-bit fields.
// A packet owns its storage until send finishes.
func peerPacket(op byte, fields ...int32) packet {
	p := make(packet, 1+4*len(fields))
	p[0] = op
	for i, n := range fields {
		le.PutUint32(p[1+4*i:], uint32(n))
	}
	return p
}

func (v *peerView) location(id int32) packet { return peerPacket(0x61, id, v.x, v.y, v.z, v.heading) }
func (v *peerView) status(id int32) packet   { return peerPacket(14, id, 2, 10, v.maxHP, 9, v.hp) }
func (v *peerView) selectable(from point) bool {
	return v != nil && !v.dead && nearCell(cellID(from), cellID(v.point)) && absDelta(from.z, v.z) <= 3000
}

func (s *play) selectPeer(peer knownPeer) error {
	id := peer.actor.id
	v := peer.actor.view.Load()
	// PlayerClick separates a new selection from a second-click interaction.
	// Keep the cast's captured victim and block interactions until it ends.
	if len(s.pending) > 0 && (s.target == id || !s.keepsCastTarget()) {
		return s.send(packet{37})
	}
	if s.health <= 0 || (!v.selectable(position(s.selected)) && !s.selectableBody(peer.actor, v)) || v.generation != peer.view.generation {
		return s.send(packet{37})
	}
	if s.target == id {
		if v.store != nil {
			return s.viewPrivate(id, v.store)
		}
		if v.shop != nil {
			return s.shopList(id, v)
		}
		return s.send(v.location(id))
	}
	if err := s.stopAttack(); err != nil {
		return err
	}
	s.target = id
	return s.send(v.location(id), packet{0xa6}.ints(id).short(0).ints(0), v.status(id))
}

func (s *play) syncPeers() error {
	if s.actor == nil {
		return nil
	}
	if err := s.followPet(); err != nil {
		return err
	}
	c := s.selected
	next := s.nearbyPeers()
	var out []packet
	for id, prev := range s.peers {
		peer := next[id]
		gone := peer.actor != prev.actor || peer.view.generation != prev.view.generation
		if s.target == id && (gone || s.health <= 0 || !peer.view.selectable(position(c)) && !s.raising() && !s.selectableBody(peer.actor, peer.view)) {
			s.target = 0
			out = append(out, peerPacket(0x2a, c.ObjectID, c.PosX, c.PosY, c.PosZ, 0))
		}
		if prev.view.pet.id != 0 && (gone || peer.view.pet.id != prev.view.pet.id) {
			if s.target == prev.view.pet.id {
				s.target = 0
				out = append(out, peerPacket(0x2a, c.ObjectID, c.PosX, c.PosY, c.PosZ, 0))
			}
			out = append(out, packet{0x12}.ints(prev.view.pet.id, 0))
		}
		if gone {
			out = append(out, peerPacket(0x12, id, 0))
		}
	}
	var targeting []packet
	for id, peer := range next {
		prev := s.peers[id]
		old, v := prev.view, peer.view
		// Track only targets this particular observer can resolve. A mob
		// entering or leaving view must update targeting even on a stationary bot.
		if v.monsterTarget != nil && s.visible[v.target] != v.monsterTarget {
			masked := *v
			masked.target, masked.monsterTarget = 0, nil
			peer.view = &masked
			next[id] = peer
			v = peer.view
		}
		fresh := prev.actor != peer.actor || old.generation != v.generation
		if fresh || old.peerLook != v.peerLook || old.dead != v.dead {
			out = append(out, v.info(id))
			if v.store != nil {
				out = append(out, v.store.sign(id))
			}
			if v.shop != nil {
				out = append(out, packet{0xdb}.ints(id).text(v.title))
			}
		}
		if v.pet.id != 0 {
			if fresh || old.pet.id != v.pet.id || old.petGear != v.petGear {
				pet := &npc{id: v.pet.id, point: v.pet.pos, data: v.pet.template.npc}
				out = append(out, pet.infoGear(s.game.mods, v.petGear))
			} else if old.pet.pos != v.pet.pos {
				out = append(out, v.pet.moveFrom(old.pet.pos))
			}
			if !fresh && old.pet.id == v.pet.id && old.petDead && !v.petDead {
				out = append(out, packet{7}.ints(v.pet.id))
			}
			if v.petDead && (fresh || old.pet.id != v.pet.id || !old.petDead) {
				out = append(out, packet{6}.ints(v.pet.id).zero(24))
			}
		}
		if v.moving && (fresh || !old.moving || old.dest != v.dest) {
			out = append(out, peerPacket(1, id, v.dest.x, v.dest.y, v.dest.z, v.x, v.y, v.z))
		} else if !fresh && !v.moving && (old.moving || old.point != v.point || old.heading != v.heading) {
			out = append(out, v.location(id))
		}
		if s.target == id && !fresh && (v.hp != old.hp || v.maxHP != old.maxHP) {
			out = append(out, v.status(id))
		}
		if fresh || old.target != v.target || old.monsterTarget != v.monsterTarget {
			if v.target != 0 && (v.target == c.ObjectID || next[v.target].actor != nil || v.monsterTarget != nil) {
				targeting = append(targeting, peerPacket(0x29, id, v.target, v.x, v.y, v.z, 0))
			} else if !fresh && old.target != 0 {
				targeting = append(targeting, peerPacket(0x2a, id, v.x, v.y, v.z, 0))
			}
		}
	}
	clear(s.peers)
	s.sparePeers, s.peers = s.peers, next
	s.publishPeer()
	return s.send(append(out, targeting...)...)
}
