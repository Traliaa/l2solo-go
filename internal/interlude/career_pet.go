package interlude

import "time"

// Separate threat identity. Loot and quest ownership still belong to the player.
// Only the owning session mutates the pet. NPCs read the atomic presence.
type duelPet struct {
	heading            int32
	ailments           map[string]herbEffect
	poisonPart         float64
	effects, ready     map[int32]time.Time
	cast               *petCast
	feedAt             time.Time
	bag                petBag
	actor              *participant
	hp, maxHP, mp, fed int32
	until              time.Time
	xp                 petExperience
	body               *wolfBody
	offered            bool
	reviveRequest      uint32
}

func (s *play) petDead() bool {
	return s.career != nil && s.career.pet.actor != nil && s.career.pet.hp == 0
}
func (s *play) detachDuelPet() {
	if s.career != nil && s.career.pet.actor != nil {
		s.career.pet.actor.here.Store(nil)
		s.career.pet = duelPet{}
		s.career.attack = duelAttack{}
	}
}
func (s *play) petCombatant(n *npc) *participant {
	if s.career == nil || s.pet.id == 0 || s.petDead() || ((n.data.ID < 27102 || n.data.ID > 27107) && !n.monster()) {
		return nil
	}
	return s.career.pet.actor
}
func (s *play) damageDuelPet(n *npc, now time.Time, damage int32) error {
	out, err := s.applyDuelPetDamage(n, now, damage)
	if err != nil || len(out) == 0 {
		return err
	}
	return s.send(out...)
}

func (s *play) applyDuelPetDamage(n *npc, now time.Time, damage int32) ([]packet, error) {
	p := &s.career.pet
	if now.Before(p.effects[4515]) || p.actor == nil || p.hp <= 0 || damage <= 0 || !s.hasPetControl() {
		return nil, nil
	}
	if err := s.changePet(func(r *petRow) error {
		if r.Hp == 0 {
			return errRefused
		}
		r.Hp = max(0, r.Hp-damage)
		if r.Hp == 0 {
			w := s.pet.template
			if w.npc.CorpseTime <= 0 || s.duelControlItem() == nil {
				return errRefused
			}
			x := petExperience{current: r.Xp}
			x.lose(w)
			r.Xp, r.BeforeXp = x.current, x.before
			_, a := x.stats(w)
			r.Mp = min(r.Mp, a["org_mp"])
			r.Fed = min(r.Fed, a["max_meal"])
			r.UntilMs = now.Add(time.Duration(w.npc.CorpseTime) * time.Second).UnixMilli()
			r.X, r.Y, r.Z = s.pet.pos.x, s.pet.pos.y, s.pet.pos.z
		}
		return nil
	}); err != nil {
		return nil, err
	}
	id := p.actor.id
	out := []packet{packet{14}.ints(id, 2, 9, p.hp, 10, p.maxHP)}
	if p.hp == 0 {
		clear(p.ailments)
		p.poisonPart = 0
		clear(p.effects)
		p.cast = nil
		if d := s.pet.template.npc; d.CorpseTime > 0 && s.duelControlItem() != nil {
			p.until = now.Add(time.Duration(d.CorpseTime) * time.Second)
			s.bindWolfBody()
			out = []packet{packet{14}.ints(id, 2, 9, 0, 10, p.maxHP), s.wolfStatus()}
		}
		p.actor.here.Store(nil)
		s.career.attack = duelAttack{}
		s.publishPeer()
		out = append(out, packet{6}.ints(id).zero(24), packet{0x64}.ints(1519, 0))
		if err := s.duelLoss(n, now); err != nil {
			return nil, err
		}
	}
	return out, nil
}
