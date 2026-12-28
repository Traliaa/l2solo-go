// CT0 World, Player.setTarget, CharInfo and target packets. See NOTICE.
package interlude

// Only the owning session writes player state. The public snapshot contains
// neither account data nor references to mutable inventory or session fields.
type peerLook struct {
	name                                             string
	race, sex, class, hair, color, face              int32
	gear                                             [12]int32
	run, walk, swimRun, swimWalk, pSpeed, mSpeed, cp int32
	speed, attackSpeed, radius, height               float64
	walking                                          bool
}
type peerView struct {
	pet                   petView
	generation            uint64
	level, con, men, mDef int32
	peerLook
	point
	heading, hp, maxHP, target int32
	dead, moving               bool
	dest                       point
}
type knownPeer struct {
	actor *participant
	view  *peerView
}

func (s *play) publishPeer() {
	c := s.selected
	t, _, _ := s.attributes()
	v := peerView{pet: s.pet, level: t.level, con: t.con, men: t.men, mDef: t.mDef, point: position(c), heading: c.Heading, hp: int32(s.health), maxHP: int32(t.hp), dead: s.health <= 0,
		peerLook: peerLook{name: c.Name, race: t.race, sex: c.Sex, class: c.ClassID, hair: c.Hair, color: c.Color, face: c.Face,
			run: t.run, walk: t.walk, swimRun: t.swimRun, swimWalk: t.swimWalk, pSpeed: t.pSpeed, mSpeed: t.mSpeed, cp: int32(t.cp),
			speed: t.mods.dexAt(t.dex), attackSpeed: t.atkSpeedRatio, radius: t.radius[c.Sex], height: t.height[c.Sex], walking: s.walking}}
	var slots [17]int32
	for _, item := range s.bag() {
		if item.EquippedSlot >= 0 && item.EquippedSlot < int32(len(slots)) {
			slots[item.EquippedSlot] = item.ItemID
		}
	}
	for i, slot := range [...]int{0, 6, 7, 8, 9, 10, 11, 12, 13, 7, 15, 16} {
		v.gear[i] = slots[slot]
	}
	if n := len(s.move.path); n > 0 {
		v.moving = true
		v.dest = s.move.path[n-1]
	}
	if _, ok := s.peers[s.target]; ok && !v.dead {
		v.target = s.target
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
	s.actor.publishView(&v)
}

func (v *peerView) info(id int32) packet {
	p := packet{3}.ints(v.x, v.y, v.z, 0, id).text(v.name).ints(v.race, v.sex, v.class)
	// Public display IDs and augmentation slots only.
	p = p.ints(v.gear[:]...).zero(12*4).ints(0, 0, v.mSpeed, v.pSpeed, 0, 0)
	p = p.ints(v.run, v.walk, v.swimRun, v.swimWalk, 0, 0, 0, 0).doubles(v.speed, v.attackSpeed, v.radius, v.height)
	p = p.ints(v.hair, v.color, v.face).text("").zero(5 * 4)
	run, dead := byte(1), byte(0)
	if v.walking {
		run = 0
	}
	if v.dead {
		dead = 1
	}
	p = p.bytes(1, run, 0, dead, 0, 0, 0).zero(2 + 1 + 4 + 1 + 2)
	p = p.ints(v.class, v.cp, 0).zero(2 + 4 + 3 + 12)
	return p.ints(0xffffff, v.heading, 0, 0, 0xffff77, 0)
}

func (v *peerView) location(id int32) packet { return packet{0x61}.ints(id, v.x, v.y, v.z, v.heading) }
func (v *peerView) status(id int32) packet   { return packet{14}.ints(id, 2, 10, v.maxHP, 9, v.hp) }
func (v *peerView) selectable(from point) bool {
	return v != nil && !v.dead && nearCell(cellID(from), cellID(v.point)) && absDelta(from.z, v.z) <= 3000
}

func (s *play) selectPeer(peer knownPeer) error {
	id := peer.actor.id
	v := peer.actor.view.Load()
	if s.health <= 0 || len(s.pending) > 0 || !v.selectable(position(s.selected)) || v.generation != peer.view.generation {
		return s.send(packet{37})
	}
	if s.target == id {
		return s.send(v.location(id))
	}
	if err := s.stopAttack(); err != nil {
		return err
	}
	s.target = id
	return s.send(v.location(id), packet{0xa6}.ints(id).short(0).ints(0), v.status(id))
}

// Take snapshots under the registry lock. Packet writes stay on the receiver's
// own goroutine and never hold the registry lock.
func (s *play) nearbyPeers() map[int32]knownPeer {
	var next map[int32]knownPeer
	k := cellID(position(s.selected))
	s.game.mu.Lock()
	defer s.game.mu.Unlock()
	for actor := range s.game.chat {
		if actor.id == s.selected.ObjectID {
			continue
		}
		v := actor.view.Load()
		if v == nil || !nearCell(k, cellID(v.point)) {
			continue
		}
		if next == nil {
			next = make(map[int32]knownPeer)
		}
		next[actor.id] = knownPeer{actor, v}
	}
	return next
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
		if s.target == id && (gone || s.health <= 0 || !peer.view.selectable(position(c))) {
			s.target = 0
			out = append(out, packet{0x2a}.ints(c.ObjectID, c.PosX, c.PosY, c.PosZ, 0))
		}
		if prev.view.pet.id != 0 && (gone || peer.view.pet.id != prev.view.pet.id) {
			out = append(out, packet{0x12}.ints(prev.view.pet.id, 0))
		}
		if gone {
			out = append(out, packet{0x12}.ints(id, 0))
		}
	}
	var targeting []packet
	for id, peer := range next {
		prev := s.peers[id]
		old, v := prev.view, peer.view
		fresh := prev.actor != peer.actor || old.generation != v.generation
		if fresh || old.peerLook != v.peerLook || old.dead != v.dead {
			out = append(out, v.info(id))
		}
		if v.pet.id != 0 {
			if fresh || old.pet.id != v.pet.id {
				pet := &npc{id: v.pet.id, point: v.pet.pos, data: v.pet.template.npc}
				out = append(out, pet.info(s.game.mods))
			} else if old.pet.pos != v.pet.pos {
				out = append(out, v.pet.moveFrom(old.pet.pos))
			}
		}
		if v.moving && (fresh || !old.moving || old.dest != v.dest) {
			out = append(out, packet{1}.ints(id, v.dest.x, v.dest.y, v.dest.z, v.x, v.y, v.z))
		} else if !fresh && !v.moving && (old.moving || old.point != v.point || old.heading != v.heading) {
			out = append(out, v.location(id))
		}
		if s.target == id && !fresh && (v.hp != old.hp || v.maxHP != old.maxHP) {
			out = append(out, v.status(id))
		}
		if fresh || old.target != v.target {
			if v.target != 0 && (v.target == c.ObjectID || next[v.target].actor != nil) {
				targeting = append(targeting, packet{0x29}.ints(id, v.target, v.x, v.y, v.z, 0))
			} else if !fresh && old.target != 0 {
				targeting = append(targeting, packet{0x2a}.ints(id, v.x, v.y, v.z, 0))
			}
		}
	}
	s.peers = next
	s.publishPeer()
	return s.send(append(out, targeting...)...)
}
