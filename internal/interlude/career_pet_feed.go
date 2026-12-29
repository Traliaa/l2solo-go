package interlude

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	db "l2solo/internal/interlude/profession/professiondb"
)

func (p *gamePack) loadPetFood(root string, pets []*petTemplate) error {
	var list struct {
		Skills []struct {
			ID   int32 `xml:"id,attr"`
			Feed int32 `xml:"feed"`
		} `xml:"skill"`
	}
	if err := readDataXML(filepath.Join(root, "data", "stats", "skills", "02000-02099.xml"), &list); err != nil {
		return err
	}
	for _, w := range pets {
		d, err := p.readItem(root, w.food)
		if err != nil {
			return err
		}
		if d.handler != "PetFood" || !d.stackable || d.shotLevel != 1 || w.hungry <= 0 || w.hungry > 100 {
			return fmt.Errorf("invalid pet food %d", w.food)
		}
		for _, skill := range list.Skills {
			if skill.ID == d.shotSkill {
				w.feed = skill.Feed
			}
		}
		if w.feed <= 0 {
			return fmt.Errorf("missing pet feed power %d", d.shotSkill)
		}
		for _, a := range w.levels[1 : len(w.levels)-1] {
			for _, k := range []string{"consume_meal_in_normal", "consume_meal_in_battle"} {
				if v, ok := a[k]; !ok || v < 0 {
					return fmt.Errorf("bad %s for %d", k, w.food)
				}
			}
		}
		p.defs[w.food] = d
	}
	return nil
}

func (s *play) petFeedTick(now time.Time) error {
	p := &s.career.pet
	if p.actor == nil || p.hp == 0 || p.feedAt.IsZero() || now.Before(p.feedAt) {
		return nil
	}
	if err := s.feedPet(0, now.Before(s.career.attack.ready)); err != nil {
		return err
	}
	if p.actor != nil {
		p.feedAt = p.feedAt.Add(10 * time.Second)
	}
	return nil
}

// Pet.FeedTask checks zero before trying automatic food. Manual use can
// still rescue a starving pet that has not left.
func (s *play) feedPet(object int32, battle bool) error {
	w := s.pet.template
	auto := object == 0
	var ate, hungry, left bool
	err := s.changePetTx(func(ctx context.Context, tx *sql.Tx, r *petRow) error {
		if r.Hp == 0 {
			return errRefused
		}
		_, a := (petExperience{current: r.Xp}).stats(w)
		limit := float32(w.hungry) / 100 * float32(a["max_meal"])
		if auto {
			cost := a["consume_meal_in_normal"]
			if battle {
				cost = a["consume_meal_in_battle"]
			}
			r.Fed = max(0, r.Fed-cost)
			if r.Fed == 0 {
				left = s.pathRoll(100) < 30
				r.Active = !left
				return nil
			}
			if float32(r.Fed) >= limit {
				return nil
			}
		}
		q := db.New(tx)
		items, err := s.game.readPetBag(ctx, q, r.ControlID)
		if err != nil {
			return err
		}
		for _, v := range items {
			if v.ItemID != w.food || (!auto && v.ObjectID != object) {
				continue
			}
			if err := resizePetItem(ctx, q, r.ControlID, v, -1); err != nil {
				return err
			}
			r.Fed = min(a["max_meal"], r.Fed+w.feed)
			ate, hungry = true, float32(r.Fed) < limit
			return nil
		}
		if !auto {
			return errRefused
		}
		return nil
	})
	if errors.Is(err, errRefused) {
		return s.send(packet{0x64}.ints(972, 0))
	}
	if err != nil {
		return err
	}
	if left {
		id := s.pet.id
		s.detachDuelPet()
		s.pet, s.petControl = petView{}, 0
		s.publishPeer()
		return s.send(packet{0x64}.ints(593, 0), packet{0xb6}.ints(2, id), packet{0x12}.ints(id, 0))
	}
	out := []packet{s.wolfStatus()}
	if s.career.pet.fed == 0 {
		s.career.attack = duelAttack{}
		out = append(out, packet{0x64}.ints(1864, 0))
	}
	if ate {
		ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
		defer cancel()
		if err = s.loadPetBag(ctx); err != nil {
			return err
		}
		if auto {
			out = append(out, packet{0x64}.ints(1527, 1, 3, w.food))
		}
		d, pos := s.game.defs[w.food], s.pet.pos
		out = append(out, packet{0x48}.ints(s.pet.id, s.pet.id, d.shotSkill, d.shotLevel, 0, 0, pos.x, pos.y, pos.z, 0, pos.x, pos.y, pos.z), s.career.pet.bag.list())
		if hungry {
			out = append(out, packet{0x64}.ints(596, 0))
		}
	}
	return s.send(out...)
}
