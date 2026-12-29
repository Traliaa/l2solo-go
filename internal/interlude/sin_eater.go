package interlude

import (
	"context"
	"l2solo/internal/storage"
	"time"
)

func (s *play) sinEater() bool {
	return s.game.repent != nil && s.pet.id != 0 && s.pet.template == &s.game.repent.pet
}
func (a *participant) penanceTarget() *storage.Penance {
	if a == nil {
		return nil
	}
	p := a.penance.Load()
	if p == nil {
		return nil
	}
	v := a.view.Load()
	if v == nil || v.dead || v.pet.id == 0 || distance3(v.pet.pos, v.point) >= 1500 {
		return nil
	}
	return p
}
func (s *play) questContext(ctx context.Context) context.Context {
	p := s.actor.penanceTarget()
	if p != nil {
		// The same session processes the next tick only after the transaction ends.
		s.actor.petChanged.Store(true)
	}
	return storage.WithPenance(ctx, p)
}
func (s *play) refreshSin() error {
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	var xp int64
	err := s.game.db.QueryRowContext(ctx, `SELECT e.xp FROM interlude_sin_eaters e JOIN interlude_items i ON i.object_id=e.control_id
 WHERE i.character_id=$1 AND i.item_id=4425 AND e.control_id=$2`, s.actor.id, s.petControl).Scan(&xp)
	if err != nil {
		return err
	}
	level := int32(1)
	for level < 80 && xp >= int64(s.pet.template.levels[level]["next"]) {
		level++
	}
	s.pet.level, s.pet.xp = level, xp
	return nil
}
func (s *play) sinTick() error {
	if !s.ownsCharacter() || !s.hasPetControl() {
		return s.dismissPet()
	}
	if !s.actor.petChanged.Swap(false) {
		return nil
	}
	if err := s.refreshSin(); err != nil {
		return err
	}
	return s.send(s.petInfo())
}
