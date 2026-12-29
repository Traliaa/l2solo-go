package interlude

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"time"

	db "l2solo/internal/interlude/profession/professiondb"
)

// CT0 PlayerStat divides both awards using a Java float promoted to double.
// PetStat only credits experience. Dead and unfed pets still cost the owner.
func (g *Game) splitPetReward(r *share, w *petTemplate, row *petRow) int64 {
	x := petExperience{current: row.Xp}
	level, a := x.stats(w)
	ratio := min(1, float64(float32(a["get_exp_type"])/100))
	gain := int64(math.Round(float64(r.xp) * (1 - ratio)))
	r.xp = int64(math.Round(float64(r.xp) * ratio))
	sp := float64(r.sp)
	if r.partySP > 0 {
		sp = r.partySP
	}
	r.sp = int32(math.Round(sp * ratio))
	if row.Hp == 0 || row.Fed == 0 || gain <= 0 {
		return 0
	}
	capXP := w.levels[len(w.levels)-1]["exp"] - 1
	if row.Xp >= capXP {
		return 0
	}
	row.Xp += int32(min(gain, int64(capXP-row.Xp)))
	x.current = row.Xp
	if next, b := x.stats(w); next > level {
		row.Hp = g.petHP(w, next)
		row.Mp = b["org_mp"]
		row.Fed = min(row.Fed, b["max_meal"])
	}
	return gain
}

func (s *play) awardPet(ctx context.Context, tx *sql.Tx, r *share) (bool, error) {
	v := r.a.view.Load()
	if v == nil || v.pet.id == 0 {
		return false, nil
	}
	pos, to := v.point, v.pet.pos
	if r.a == s.actor {
		pos, to = position(s.selected), s.pet.pos
	}
	if distance3(pos, to) >= 1500 {
		return false, nil
	}
	q := db.New(tx)
	row, err := q.ActivePet(ctx, r.a.id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if row.ControlID != v.petControl || row.ItemID != v.pet.template.controlID || row.OwnerName != r.a.owner {
		return false, nil
	}
	if s.game.splitPetReward(r, v.pet.template, &row) == 0 {
		return false, nil
	}
	return true, savePet(ctx, q, row)
}

// Only the owner's game loop updates the live pet. Coalesce concurrent
// rewards by reading the committed total instead of replaying stale rows.
func (s *play) syncPetReward() error {
	if s.actor == nil || !s.actor.petDirty.Swap(false) || s.pet.id == 0 || s.petDead() {
		return nil
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	row, err := s.activePet(ctx)
	if err != nil {
		s.actor.petDirty.Store(true)
		return err
	}
	if row.ControlID != s.petControl || row.Hp == 0 {
		return nil
	}
	p := &s.career.pet
	gain := row.Xp - p.xp.current
	if gain <= 0 {
		return nil
	}
	old, _ := p.xp.stats(s.pet.template)
	s.applyPetRow(row)
	level, _ := p.xp.stats(s.pet.template)
	msg := le.AppendUint64(packet{0x64}.ints(1014, 1, 6), uint64(gain))
	out := []packet{s.wolfStatus(), msg}
	if level > old {
		out = append(out, packet{0x2d}.ints(s.pet.id, 15), s.currentPetInfo(), s.bag().list(0))
	}
	return s.send(out...)
}
