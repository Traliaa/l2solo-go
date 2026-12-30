// Initial CT0 PetInfo, PetDelete and RequestActionUse. See NOTICE.
package interlude

import (
	"context"
	"time"

	"l2solo/internal/storage"
)

// The non-stackable collar or flute is the persistent identity. Only its owner
// retains the inventory object ID. Peers receive a temporary world ID.
type petView struct {
	dead     bool
	template *petTemplate
	id       int32
	pos      point
	level    int32
	xp       int64
}

func (s *play) callPet(item *held) error {
	if s.mount != 0 || !s.ownsCharacter() || item == nil || s.game.petFor(item.ItemID) == nil || item.Quantity != 1 || item.EquippedSlot != -1 || s.pet.id != 0 || s.sitting {
		return s.send(packet{37})
	}
	if s.career != nil || s.game.gludio == nil || item.ItemID == manacles {
		return s.spawnCompanion(s.game.petFor(item.ItemID), item.ObjectID, s.commandTime())
	}
	a := s.game.petFor(item.ItemID).stats
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	r, err := s.game.q.CallPet(ctx, storage.CallPetParams{ObjectID: item.ObjectID, ItemID: item.ItemID, CharacterID: s.actor.id, OwnerName: s.user, Xp: a["exp"], Hp: a["org_hp"], Mp: a["org_mp"], Fed: a["max_meal"]})
	if err != nil {
		return s.exchangeResult(err)
	}
	return s.spawnStoredPet(r, s.commandTime())
}
func (s *play) questTemplate(t *petTemplate) bool {
	if t == nil {
		return false
	}
	if s.game.repent != nil && t == &s.game.repent.pet {
		return true
	}
	if s.game.report.BigAdventure {
		for i := int32(4422); i <= 4424; i++ {
			if t == s.game.petFor(i) {
				return true
			}
		}
		for i := int32(3500); i <= 3502; i++ {
			if t == s.game.petFor(i) {
				return true
			}
		}
	}
	return false
}
func (s *play) questPet() bool { return s.questTemplate(s.pet.template) }
func (v petView) servitor() bool {
	return v.template != nil && v.template.npc != nil && v.template.summon != nil
}
func (v petView) kind() int32 {
	if v.servitor() {
		return 1
	}
	return 2
}
func (s *play) spawnCompanion(t *petTemplate, control int32, now time.Time) error {
	w := &s.game.spirits
	w.mu.Lock()
	w.next++
	id := 0x28000000 + w.next
	w.mu.Unlock()
	pos := position(s.selected)
	for _, dx := range []int32{40, -40} {
		a := pos
		a.x += dx
		if h, ok := s.game.geo.nearest(a); ok && h.mask != 0 && absDelta(pos.z, h.z) < 40 {
			a.z = h.z
			pos = a
			break
		}
	}
	s.pet = petView{template: t, id: id, pos: pos}
	s.petControl = control
	// Servitors have no control item and live only for the duration of the summon.
	if s.career != nil && !s.pet.servitor() {
		if err := s.summonStoredPet(); err != nil {
			s.pet, s.petControl = petView{}, 0
			return err
		}
		s.publishPeer()
		return s.send(s.currentPetInfo(), s.career.pet.bag.list())
	}
	if control == 0 || s.companion.stored.ControlID == 0 {
		s.companion = siegeCompanion{hp: t.stats["org_hp"]}
	} else if s.companion.hp == 0 {
		r := s.companion.stored
		s.pet.dead = true
		s.pet.pos = point{r.X, r.Y, r.Z}
		if now.UnixMilli() >= r.UntilMs {
			return s.decayPet(now)
		}
	}
	s.companion.mp = t.stats["org_mp"]
	if s.companion.stored.ControlID != 0 {
		ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
		defer cancel()
		gear, e := s.readPetGear(ctx, s.game.q)
		if e != nil {
			return e
		}
		s.companion.gear = gear
		s.companion.mp = s.companion.stored.Mp
	}
	if s.pet.servitor() {
		s.companion.upkeep = now.Add(t.summon.interval())
		s.companion.expires = now.Add(time.Duration(t.summon.LifeTime) * time.Second)
		s.restoreServitorEffects(now)
	}
	if s.sinEater() {
		if s.journal[422] != 16 {
			s.pet = petView{}
			s.petControl = 0
			return s.send(packet{37})
		}
		if err := s.refreshSin(); err != nil {
			s.pet = petView{}
			s.petControl = 0
			return err
		}
		s.actor.penance.Store(&storage.Penance{Character: s.actor.id, Control: s.petControl, MaxXP: int64(s.pet.template.levels[80]["next"]) - 1})
	} else if s.questPet() {
		if err := s.refreshDragon(); err != nil {
			s.pet = petView{}
			s.petControl = 0
			return err
		}
	}
	s.publishPeer()
	out := []packet{s.petInfo(), s.companion.gear.list()}
	if s.pet.dead {
		out = append(out, packet{6}.ints(id).zero(24))
	}
	return s.send(out...)
}

func (s *play) dismissPet() error { return s.removePet(false) }
func (s *play) removePet(erase bool) error {
	id := s.pet.id
	if id == 0 {
		return s.send(packet{37})
	}
	if s.petDead() {
		return s.send(packet{0x64}.ints(589, 0))
	}
	if s.career != nil && s.hasPetControl() {
		if err := s.storeDismissal(erase); err != nil {
			return err
		}
	}
	s.detachDuelPet()
	if s.pet.dead {
		return s.send(packet{37})
	}
	if s.career == nil && s.hasPetControl() {
		if err := s.persistPet(s.commandTime(), false); err != nil {
			return err
		}
	}
	if !erase {
		s.rememberServitor(s.snapshotServitor(s.commandTime(), false))
	} else if s.pet.servitor() {
		delete(s.pausedServitors, [2]int32{s.activeSlot, s.pet.template.summon.ID})
	}
	kind := s.pet.kind()
	if s.target == id {
		s.target = 0
	}
	s.companion = siegeCompanion{}
	if s.actor != nil {
		s.actor.penance.Store(nil)
	}
	s.pet = petView{}
	s.dragonTarget = nil
	s.petControl = 0
	s.publishPeer()
	return s.send(packet{0xb6}.ints(kind, id), packet{0x12}.ints(id, 0))
}

func (s *play) petInfo() packet {
	v, owner, hp := s.pet, s.selected.Name, s.companion.hp
	w := v.template
	now := s.commandTime()
	x := s.companionStats(now)
	casting := int32(333 * s.servitorCasting(now))
	gear := s.companion.gear.gear()
	dead, anim := byte(0), byte(2)
	if v.dead {
		dead, anim = 1, 0
	}
	d, a := w.npc, w.stats
	level, xp := d.Level, int64(a["exp"])
	if v.level > 0 {
		level, xp = v.level, v.xp
		a = w.levels[level]
	}
	p := packet{0xb1}.ints(v.kind(), v.id, d.ID+1000000, 0, v.pos.x, v.pos.y, v.pos.z, 0, 0, casting, x.speed, x.run, d.Stats.Walk.Speed).zero(24)
	p = p.doubles(1, 1, d.Radius.Value, d.Height.Value).ints(gear[0], gear[1], 0).bytes(1, 1, 0, dead, anim).text(d.Name).text(owner)
	p = p.ints(1, 0, 0, a["max_meal"], a["max_meal"], hp, s.servitorMaxHP(now), s.companion.mp, a["org_mp"], 0, level)
	for _, xp := range []int64{xp, int64(a["exp"]), int64(a["next"])} {
		p = le.AppendUint64(p, uint64(xp))
	}
	return p.ints(int32(s.companion.gear.weight()), a["load"], int32(x.attack), int32(x.defence), int32(x.magic), int32(x.mDef), s.servitorAccuracy(now), s.servitorEvasion(now), x.critical, x.run, x.speed, casting, 0).zero(6).ints(a["soulshot_count"], a["spiritshot_count"])
}
func (w *petTemplate) info(v petView, owner string, hp, maxHP int32) packet {
	return w.infoXP(v, owner, hp, maxHP, petExperience{current: w.stats["exp"]})
}
func (w *petTemplate) infoXP(v petView, owner string, hp, maxHP int32, x petExperience) packet {
	_, a := x.stats(w)
	return w.petInfo(v, owner, hp, maxHP, x, a["org_mp"], a["max_meal"], 0, nil)
}
func (w *petTemplate) petInfo(v petView, owner string, hp, maxHP int32, x petExperience, mp, fed, load int32, vitals *petStats) packet {
	d := w.npc
	level, a := x.stats(w)
	if vitals == nil {
		vitals = &petStats{speed: d.Stats.Attack.Speed, casting: 333, run: d.Stats.Run.Speed, attack: float64(a["org_pattack"]), defence: float64(a["org_pdefend"]), magic: float64(a["org_mattack"]), mDef: float64(a["org_mdefend"])}
	}
	p := packet{0xb1}.ints(2, v.id, d.ID+1000000, 0, v.pos.x, v.pos.y, v.pos.z, 0, 0, vitals.casting, vitals.speed, vitals.run, d.Stats.Walk.Speed).zero(24)
	dead, animation := byte(0), byte(2)
	if hp == 0 && maxHP > 0 {
		dead, animation = 1, 0 // Summon.sendInfo on reconnect, not a new summon.
	}
	p = p.doubles(1, 1, d.Radius.Value, d.Height.Value).ints(vitals.gear[0], vitals.gear[1], 0).bytes(1, 1, 0, dead, animation).text(d.Name).text(owner)
	p = p.ints(1, 0, 0, fed, a["max_meal"], hp, maxHP, mp, a["org_mp"], 0, level)
	for _, xp := range []int32{x.current, min(x.current, a["exp"]), a["next"]} {
		p = le.AppendUint64(p, uint64(xp))
	}
	return p.ints(load, a["load"], int32(vitals.attack), int32(vitals.defence), int32(vitals.magic), int32(vitals.mDef), vitals.hit, vitals.evasion, vitals.critical, vitals.run, vitals.speed, vitals.casting, 0).zero(6).ints(a["soulshot_count"], a["spiritshot_count"])
}

func (v petView) moveFrom(from point) packet {
	if distance3(from, v.pos) > 1000 {
		return packet{0x61}.ints(v.id, v.pos.x, v.pos.y, v.pos.z, 0)
	}
	return packet{1}.ints(v.id, v.pos.x, v.pos.y, v.pos.z, from.x, from.y, from.z)
}

func (s *play) followPet() error {
	if s.pet.id == 0 || s.petDead() {
		return nil
	}
	if s.pet.dead {
		return s.decayPet(s.commandTime())
	}
	if s.health <= 0 || !s.pet.servitor() && !s.hasPetControl() {
		return s.dismissPet()
	}
	if s.betrayed(s.commandTime()) || s.petRooted(s.commandTime()) || s.career != nil && s.career.pet.cast != nil {
		return nil
	}
	if s.career != nil && (s.career.attack.target != nil || s.career.attack.pickup != nil) {
		return nil
	}
	pos := position(s.selected)
	if distance3(pos, s.pet.pos) <= 90 {
		return nil
	}
	if s.battlefield != nil && (s.companion.hold || s.companion.field != nil || s.companion.cast != nil) && distance3(pos, s.pet.pos) <= 3000 {
		return nil
	}
	prev := s.pet.pos
	// Follow the owner's last traversed position instead of advancing into
	// unexplored terrain. Large jumps are teleports, not running segments.
	s.pet.pos = pos
	if s.career != nil && s.career.pet.actor != nil {
		level, _ := s.career.pet.xp.stats(s.pet.template)
		s.career.pet.actor.here.Store(&presence{pos, level})
	}
	return s.send(s.pet.moveFrom(prev))
}
func (s *play) hasPetControl() bool {
	for _, v := range s.bag() {
		if v.ObjectID == s.petControl && s.game.petFor(v.ItemID) == s.pet.template {
			return true
		}
	}
	return false
}
