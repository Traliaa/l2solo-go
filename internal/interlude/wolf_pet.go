// Initial CT0 PetInfo, PetDelete and RequestActionUse. See NOTICE.
package interlude

// The non-stackable collar or flute is the persistent identity. Only its owner
// retains the inventory object ID. Peers receive a temporary world ID.
type petView struct {
	template *petTemplate
	id       int32
	pos      point
}

func (s *play) callPet(item *held) error {
	if !s.ownsCharacter() || item == nil || s.game.petFor(item.ItemID) == nil || item.Quantity != 1 || item.EquippedSlot != -1 || s.pet.id != 0 || s.sitting {
		return s.send(packet{37})
	}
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
	s.pet = petView{template: s.game.petFor(item.ItemID), id: id, pos: pos}
	s.petControl = item.ObjectID
	s.publishPeer()
	return s.send(s.pet.template.info(s.pet, s.selected.Name), packet{0xb2}.short(0))
}

func (s *play) dismissPet() error {
	id := s.pet.id
	if id == 0 {
		return s.send(packet{37})
	}
	s.pet = petView{}
	s.petControl = 0
	s.publishPeer()
	return s.send(packet{0xb6}.ints(2, id), packet{0x12}.ints(id, 0))
}

func (w *petTemplate) info(v petView, owner string) packet {
	d, a := w.npc, w.stats
	p := packet{0xb1}.ints(2, v.id, d.ID+1000000, 0, v.pos.x, v.pos.y, v.pos.z, 0, 0, 333, d.Stats.Attack.Speed, d.Stats.Run.Speed, d.Stats.Walk.Speed).zero(24)
	p = p.doubles(1, 1, d.Radius.Value, d.Height.Value).zero(12).bytes(1, 1, 0, 0, 2).text(d.Name).text(owner)
	p = p.ints(1, 0, 0, a["max_meal"], a["max_meal"], a["org_hp"], a["org_hp"], a["org_mp"], a["org_mp"], 0, d.Level)
	for _, xp := range []int32{a["exp"], a["exp"], a["next"]} {
		p = le.AppendUint64(p, uint64(xp))
	}
	return p.ints(0, a["load"], a["org_pattack"], a["org_pdefend"], a["org_mattack"], a["org_mdefend"], 0, 0, 0, d.Stats.Run.Speed, d.Stats.Attack.Speed, 333, 0).zero(6).ints(a["soulshot_count"], a["spiritshot_count"])
}

func (v petView) moveFrom(from point) packet {
	if distance3(from, v.pos) > 1000 {
		return packet{0x61}.ints(v.id, v.pos.x, v.pos.y, v.pos.z, 0)
	}
	return packet{1}.ints(v.id, v.pos.x, v.pos.y, v.pos.z, from.x, from.y, from.z)
}

func (s *play) followPet() error {
	if s.pet.id == 0 {
		return nil
	}
	if s.health <= 0 || !s.hasPetControl() {
		return s.dismissPet()
	}
	pos := position(s.selected)
	if distance3(pos, s.pet.pos) <= 90 {
		return nil
	}
	prev := s.pet.pos
	// Follow the owner's last traversed position instead of advancing into
	// unexplored terrain. Large jumps are teleports, not running segments.
	s.pet.pos = pos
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
