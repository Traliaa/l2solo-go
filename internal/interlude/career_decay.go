package interlude

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// Player.deleteMe leaves the dead pet in World. The next session attaches to
// that same object. Never retain a play, a connection or a character bag here.
type wolfOwner struct {
	user      string
	character int32
}
type fallenWolf struct {
	mu     sync.Mutex
	view   petView
	collar int32
	until  time.Time
}
type wolfWorld struct {
	offline sync.Map // wolfOwner -> *fallenWolf
	stop    context.CancelFunc
}

func (s *play) parkWolf() {
	if !s.petDead() || s.career.pet.until.IsZero() || !s.hasPetControl() {
		return
	}
	key := wolfOwner{s.user, s.actor.id}
	s.game.wolves.offline.Store(key, &fallenWolf{view: s.pet, collar: s.petControl, until: s.career.pet.until})
}

// Match the control object, never the first control item of the same type.
func (s *play) duelControlItem() *held {
	for _, v := range s.bag() {
		if v.ObjectID == s.petControl && s.pet.template != nil && v.ItemID == s.pet.template.controlID && v.EquippedSlot == -1 && v.Quantity == 1 && s.game.petFor(v.ItemID) == s.pet.template {
			return &v
		}
	}
	return nil
}

// Quest-only templates have no level bases for petHP. Match the control
// registry used by callPet, then validate the exact object in duelControlItem.
func (s *play) carriesPetControl() bool {
	for _, item := range s.bag() {
		if w := s.game.petFor(item.ItemID); w != nil && len(w.base) > 0 {
			return true
		}
	}
	return false
}

func (s *play) resumeWolf(ctx context.Context, now time.Time) ([]packet, error) {
	if s.career == nil {
		return nil, nil
	}
	key := wolfOwner{s.user, s.actor.id}
	world := &s.game.wolves.offline
	var wolf *fallenWolf
	if v, ok := world.Load(key); ok {
		wolf = v.(*fallenWolf)
		wolf.mu.Lock()
		defer wolf.mu.Unlock()
	}
	// The offline timer can run between character selection and EnterWorld.
	if wolf == nil && !s.carriesPetControl() {
		return nil, nil
	}
	query, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := s.loadBags(query); err != nil {
		return nil, err
	}
	r, err := s.activePet(query)
	if err != nil {
		return nil, err
	}
	if wolf != nil && !world.CompareAndDelete(key, wolf) {
		return nil, nil
	}
	if !r.Active {
		return nil, nil
	}
	s.petControl = r.ControlID
	s.pet = petView{template: s.game.petFor(r.ItemID), pos: position(s.selected)}
	if wolf != nil && wolf.collar == r.ControlID && r.Hp == 0 {
		s.pet = wolf.view
	} else {
		s.pet.id = s.game.nextPetID()
		if r.Hp == 0 {
			s.pet.pos = point{r.X, r.Y, r.Z}
		}
	}
	if s.duelControlItem() == nil || len(s.pet.template.base) == 0 {
		s.pet, s.petControl = petView{}, 0
		return nil, errRefused
	}
	s.attachStoredPet(r)
	if err = s.loadPetBag(query); err != nil {
		return nil, err
	}
	p := &s.career.pet
	if wolf != nil && wolf.collar == r.ControlID && p.hp == 0 && wolf.until.UnixMilli() == r.UntilMs {
		p.until = wolf.until
		p.body.until = wolf.until
	}
	if p.hp > 0 {
		s.publishPeer()
		return []packet{s.currentPetInfo(), p.bag.list()}, nil
	}
	if now.UnixMilli() > p.until.UnixMilli() {
		if err := s.expireWolf(now); err != nil {
			return nil, err
		}
		return []packet{wolfGone(r.ItemID)}, nil
	}
	s.publishPeer()
	return []packet{s.currentPetInfo(), p.bag.list(), packet{6}.ints(s.pet.id).zero(24)}, nil
}
func wolfGone(item int32) packet { return packet{0x64}.ints(302, 1, 3, item) }

func (s *play) expireWolf(now time.Time) error {
	v := s.duelControlItem()
	if v == nil {
		return errRefused
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	if err := s.game.releasePet(ctx, wolfOwner{s.user, s.actor.id}, v.ObjectID, v.ItemID, now); err != nil {
		return err
	}
	if err := s.loadBags(ctx); err != nil {
		return err
	}
	s.detachDuelPet()
	s.pet, s.petControl = petView{}, 0
	s.publishPeer()
	return nil
}
func (s *play) wolfDecay(now time.Time) error {
	p := &s.career.pet
	if !s.petDead() || p.until.IsZero() || now.UnixMilli() <= p.until.UnixMilli() {
		return nil
	}
	id, control := s.pet.id, s.pet.template.controlID
	if err := s.expireWolf(now); err != nil {
		return err
	}
	return s.send(packet{0xb6}.ints(2, id), packet{0x12}.ints(id, 0), wolfGone(control), s.bag().list(0), s.info())
}

func (g *Game) decayOffline(ctx context.Context, now time.Time) {
	world := &g.wolves.offline
	world.Range(func(k, v any) bool {
		w := v.(*fallenWolf)
		if now.UnixMilli() <= w.until.UnixMilli() {
			return true
		}
		owner := k.(wolfOwner)
		w.mu.Lock()
		defer w.mu.Unlock()
		if current, _ := world.Load(k); current != w {
			return true
		}
		query, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		err := g.releasePet(query, owner, w.collar, w.view.template.controlID, now)
		if err == nil {
			world.CompareAndDelete(k, w)
		} else if ctx.Err() == nil {
			slog.Warn("offline pet decay failed", "object_id", owner.character)
		}
		return ctx.Err() == nil
	})
}

func (g *Game) startWolfDecay(parent context.Context) {
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	g.wolves.stop = func() { cancel(); <-done }
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				g.decayOffline(ctx, now)
			}
		}
	}()
}
