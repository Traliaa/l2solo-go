package interlude

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"math"
	"time"

	"l2solo/internal/storage"
)

// The control item survives world object replacement. Never keep a database
// lock while a guard is selecting targets or applying an area effect.
func (s *play) resumePet(now time.Time) error {
	if s.career != nil || s.game.gludio == nil || s.game.q == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	r, e := s.game.q.ActivePet(ctx, storage.ActivePetParams{CharacterID: s.actor.id, OwnerName: s.user})
	if errors.Is(e, sql.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	for _, i := range s.bag() {
		if i.ObjectID == r.ControlID && i.ItemID == r.ItemID && s.game.petFor(i.ItemID) != nil {
			return s.spawnStoredPet(r, now)
		}
	}
	return errRefused
}
func (s *play) spawnStoredPet(r storage.InterludeProfessionPet, now time.Time) error {
	t := s.game.petFor(r.ItemID)
	if t == nil || t.npc.CorpseTime <= 0 {
		return errRefused
	}
	s.companion = siegeCompanion{hp: r.Hp, stored: r}
	return s.spawnCompanion(t, r.ControlID, now)
}
func (s *play) savePet(ctx context.Context, q *storage.Queries, hp int32, until int64, active bool) error {
	r := s.companion.stored
	pos := s.pet.pos
	var loss int32
	if hp == 0 {
		w := s.pet.template
		loss = int32(math.Round(float64(w.stats["next"]-w.stats["exp"]) * (6.5 - .07*float64(w.npc.Level)) / 100))
		if loss > r.Xp {
			loss = 0
		}
	}
	count, e := q.StorePetHealth(ctx, storage.StorePetHealthParams{ControlID: r.ControlID, CharacterID: s.actor.id, Mana: s.companion.mp, PreviousMp: r.Mp, PreviousHp: r.Hp, PreviousUntil: r.UntilMs, Hp: hp, UntilMs: until, Active: active, X: pos.x, Y: pos.y, Z: pos.z, Loss: loss})
	if e != nil {
		return e
	}
	if count != 1 {
		return errRefused
	}
	return nil
}
func (s *play) persistPet(now time.Time, active bool) error {
	c := &s.companion
	if c.stored.ControlID == 0 || active && c.hp == c.stored.Hp && c.mp == c.stored.Mp {
		return nil
	}
	var until int64
	if c.hp == 0 {
		until = now.Add(time.Duration(s.pet.template.npc.CorpseTime) * time.Second).UnixMilli()
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	if err := s.savePet(ctx, s.game.q, c.hp, until, active); err != nil {
		return err
	}
	c.stored.Mp = c.mp
	c.stored.Hp, c.stored.UntilMs = c.hp, until
	return nil
}
func (s *play) decayPet(now time.Time) error {
	r := s.companion.stored
	if !s.pet.dead || now.UnixMilli() < r.UntilMs {
		return nil
	}
	err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
		n, e := q.DecayPet(ctx, storage.DecayPetParams{ControlID: r.ControlID, CharacterID: s.actor.id, UntilMs: now.UnixMilli()})
		if e != nil {
			return e
		}
		if n != 1 {
			return errRefused
		}
		return nil
	})
	if err != nil {
		return err
	}
	id := s.pet.id
	s.pet, s.petControl, s.companion = petView{}, 0, siegeCompanion{}
	s.publishPeer()
	return s.send(packet{0xb6}.ints(2, id), packet{0x12}.ints(id, 0), s.bag().list(0))
}
func (s *play) revivePet(now time.Time) error {
	id := s.pet.id
	fail := func() error { return s.send(packet{37}) }
	valid := func(at time.Time, reach float64) bool {
		return s.ownsCharacter() && id != 0 && s.pet.id == id && s.pet.dead && s.hasPetControl() && s.health > 0 && at.UnixMilli() < s.companion.stored.UntilMs && distance3(position(s.selected), s.pet.pos) <= reach && s.game.geo != nil && s.game.geo.canSeeTarget(position(s.selected), s.pet.pos)
	}
	if s.target != id || !valid(now, 400) || len(s.pending) != 0 || now.Before(s.ready) || s.sitting || s.stall != nil || s.actor.match.Load() != nil {
		return fail()
	}
	if err := s.stopAttack(); err != nil {
		return err
	}
	if err := s.exchange(func(ctx context.Context, q *storage.Queries) error { return s.spend(ctx, q, s.findItem(6387), 1) }); err != nil {
		return s.exchangeResult(err)
	}
	s.ready = now.Add(15 * time.Second)
	s.pending = []impact{{at: s.ready, support: func(at time.Time) error {
		if !valid(at, 600) {
			return fail()
		}
		hp := max(1, s.pet.template.stats["org_hp"]*65/100)
		ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
		defer cancel()
		if err := s.savePet(ctx, s.game.q, hp, 0, true); err != nil {
			return err
		}
		s.pet.dead = false
		s.companion.hp, s.companion.stored.Hp, s.companion.stored.UntilMs = hp, hp, 0
		s.publishPeer()
		return s.send(packet{0x76}.ints(s.actor.id, 2179, 1, 1, id), packet{7}.ints(id), packet{14}.ints(id, 1, 9, hp))
	}}}
	p := position(s.selected)
	return s.send(s.bag().list(0), packet{0x48}.ints(s.actor.id, id, 2179, 1, 15000, 0, p.x, p.y, p.z, 0, s.pet.pos.x, s.pet.pos.y, s.pet.pos.z))
}

// Reserve only an offline account, using the same gate as issue/take. Never
// hold Game.mu during SQL. Online owners process decay on their own tick.
func (g *Game) decayOfflinePets(ctx context.Context, now time.Time) error {
	rows, e := g.q.ExpiredPetControls(ctx, now.UnixMilli())
	if e != nil {
		return e
	}
	for _, r := range rows {
		g.mu.Lock()
		if g.active[r.OwnerName] || now.Before(g.pending[r.OwnerName].expires) {
			g.mu.Unlock()
			continue
		}
		delete(g.pending, r.OwnerName)
		g.active[r.OwnerName] = true
		g.mu.Unlock()
		_, e = g.q.DecayPet(ctx, storage.DecayPetParams{CharacterID: r.CharacterID, ControlID: r.ControlID, UntilMs: now.UnixMilli()})
		g.mu.Lock()
		delete(g.active, r.OwnerName)
		g.mu.Unlock()
		if e != nil {
			return e
		}
	}
	return nil
}
func (g *Game) startPetDecay(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	g.stopPetDecay = func() { cancel(); <-done }
	go func() {
		defer close(done)
		timer := time.NewTicker(time.Second)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-timer.C:
				q, stop := context.WithTimeout(ctx, 3*time.Second)
				err := g.decayOfflinePets(q, now)
				stop()
				if err != nil && ctx.Err() == nil {
					slog.Warn("CT0 offline pet decay failed", "error", err)
				}
			}
		}
	}()
}
