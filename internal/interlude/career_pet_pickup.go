package interlude

import (
	"context"
	"database/sql"
	"errors"
	db "l2solo/internal/interlude/profession/professiondb"
	"time"
)

// SummonAI.thinkPickUp uses 36 plus the pet collision radius. Reserve
// the same ground object as player pickup, but never hold its lock over SQL.
func (s *play) petPickup(now time.Time) error {
	a := &s.career.attack
	v := a.pickup
	fail := func() error { a.pickup = nil; return s.send(packet{37}) }
	if !s.ownsCharacter() || s.petDead() || a.pet != s.pet.id || s.career.pet.fed <= 0 || s.duelControlItem() == nil || s.seen[v.id] != v {
		return fail()
	}
	d, ok := s.game.defs[v.item]
	if !ok || len(d.herb) > 0 || d.category == 3 || d.handler == "SummonItems" || s.game.petFor(v.item) != nil {
		return fail()
	}
	reach := 36 + s.pet.template.npc.Radius.Value
	if distance2(s.pet.pos, v.point) >= reach {
		level, _ := s.career.pet.xp.stats(s.pet.template)
		return s.chasePetTarget(now, v.point, reach, level)
	}
	a.pickup = nil
	if !s.game.geo.canMoveToTarget(s.pet.pos, v.point, geoPolicy{}) {
		return fail()
	}
	g := &s.game.ground
	g.Lock()
	roster := s.actor.roster()
	if g.items[v.id] != v || v.claimed || v.saving || (v.token != "" && !v.saved) || now.Sub(v.at) >= v.duration || v.owner != 0 && v.owner != s.actor.id && !roster.contains(v.owner) && v.protected(now) {
		g.Unlock()
		return fail()
	}
	v.claimed = true
	g.Unlock()
	if r := roster; r != nil && r.mode != 0 {
		return s.partyPickup(r, v, s.pet.id)
	}
	err := s.changePetTx(func(ctx context.Context, tx *sql.Tx, r *petRow) error {
		if v.saved {
			if err := consumeVisible(ctx, s.game.q.WithTx(tx), v.token, v.item, v.count); err != nil {
				return err
			}
		}
		q := db.New(tx)
		b, err := s.game.readPetBag(ctx, q, r.ControlID)
		if err != nil {
			return err
		}
		if r.Hp == 0 || r.Fed == 0 || !b.fits(v.item, d) {
			return errRefused
		}
		return b.add(ctx, q, r.ControlID, v.item, d, v.count)
	})
	g.Lock()
	if err != nil {
		v.claimed = false
	} else {
		delete(g.items, v.id)
	}
	g.Unlock()
	if errors.Is(err, errRefused) {
		return fail()
	}
	if err != nil {
		return err
	}
	delete(s.seen, v.id)
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	if err = s.loadPetBag(ctx); err != nil {
		return err
	}
	out := v.appendPickup(nil, s.pet.id)
	return s.send(append(out, s.career.pet.bag.list(), s.currentPetInfo())...)
}
