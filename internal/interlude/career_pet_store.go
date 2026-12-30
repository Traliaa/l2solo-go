package interlude

import (
	"context"
	"database/sql"
	"errors"
	"time"

	db "l2solo/internal/interlude/profession/professiondb"
)

type petRow = db.InterludeProfessionPet

func (g *Game) nextPetID() int32 {
	w := &g.spirits
	w.mu.Lock()
	defer w.mu.Unlock()
	w.next++
	return 0x28000000 + w.next
}

func (g *Game) loadFallenPets(ctx context.Context) error {
	query, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	rows, err := db.New(g.db).DeadPets(query)
	if err != nil {
		return err
	}
	for _, r := range rows {
		w := g.petFor(r.ItemID)
		if w == nil {
			return errRefused
		}
		v := petView{template: w, id: g.nextPetID(), pos: point{r.X, r.Y, r.Z}}
		g.wolves.offline.Store(wolfOwner{r.OwnerName, r.CharacterID}, &fallenWolf{view: v, collar: r.ControlID, until: time.UnixMilli(r.UntilMs)})
	}
	return nil
}

func (g *Game) petHP(w *petTemplate, level int32) int32 {
	return int32(w.base[level].hp * g.mods.conAt(w.npc.Stats.Con))
}

func (s *play) summonStoredPet() error {
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	w := s.pet.template
	a := w.stats
	row, err := db.New(s.game.db).CallPet(ctx, db.CallPetParams{OwnerName: s.user, CharacterID: s.actor.id, ControlID: s.petControl, ItemID: w.controlID, Xp: a["exp"], Hp: s.game.petHP(w, w.npc.Level), Mp: a["org_mp"], Fed: a["max_meal"]})
	if err != nil {
		return err
	}
	s.attachStoredPet(row)
	return s.loadPetBag(ctx)
}

func (s *play) attachStoredPet(row petRow) {
	s.career.pet = duelPet{feedAt: time.Now().Add(10 * time.Second), actor: &participant{id: s.pet.id, owner: s.user, master: s.actor}}
	p := &s.career.pet
	s.applyPetRow(row)
	if row.Hp == 0 {
		p.until = time.UnixMilli(row.UntilMs)
		p.actor.here.Store(nil)
		s.bindWolfBody()
	}
}

func (s *play) applyPetRow(r petRow) {
	p := &s.career.pet
	p.xp = petExperience{r.Xp, r.BeforeXp}
	level, _ := p.xp.stats(s.pet.template)
	p.maxHP = s.game.petHP(s.pet.template, level)
	s.setControlLevel(s.petControl, level)
	p.hp, p.mp, p.fed = r.Hp, r.Mp, r.Fed
	if p.hp > 0 {
		p.actor.here.Store(&presence{s.pet.pos, level})
	}
}

func savePet(ctx context.Context, q *db.Queries, r petRow) error {
	n, err := q.SavePet(ctx, db.SavePetParams{Xp: r.Xp, BeforeXp: r.BeforeXp, Hp: r.Hp, Mp: r.Mp, Fed: r.Fed, Active: r.Active, UntilMs: r.UntilMs, X: r.X, Y: r.Y, Z: r.Z, ControlID: r.ControlID, CharacterID: r.CharacterID})
	if err != nil {
		return err
	}
	if n != 1 {
		return errRefused
	}
	return nil
}

// Lock the same row as combat rewards. A late counterattack must not
// overwrite a level gained through a different participant's killing blow.
func (s *play) storeDismissal(erase bool) error {
	return s.changePetTx(func(ctx context.Context, tx *sql.Tx, r *petRow) error {
		r.Active = false
		if erase {
			return db.New(tx).ClearPetSkills(ctx, r.ControlID)
		}
		return nil
	})
}

func (s *play) changePet(edit func(*petRow) error) error {
	return s.changePetTx(func(_ context.Context, _ *sql.Tx, r *petRow) error { return edit(r) })
}
func (s *play) changePetTx(edit func(context.Context, *sql.Tx, *petRow) error) error {
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	tx, err := s.game.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := db.New(tx)
	r, err := q.ActivePet(ctx, s.actor.id)
	if err != nil {
		return err
	}
	if r.ControlID != s.petControl || r.OwnerName != s.user || r.ItemID != s.pet.template.controlID {
		return errRefused
	}
	if err = edit(ctx, tx, &r); err != nil {
		return err
	}
	if r.Hp == 0 {
		if err = q.ClearPetSkills(ctx, r.ControlID); err != nil {
			return err
		}
	} else if !r.Active {
		if err = q.PausePetSkills(ctx, db.PausePetSkillsParams{ControlID: r.ControlID, PausedMs: time.Now().UnixMilli()}); err != nil {
			return err
		}
	}
	if err = savePet(ctx, q, r); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	s.applyPetRow(r)
	return nil
}

func (s *play) activePet(ctx context.Context) (petRow, error) {
	r, err := db.New(s.game.db).ActivePet(ctx, s.actor.id)
	if errors.Is(err, sql.ErrNoRows) {
		return petRow{}, nil
	}
	if err == nil && r.OwnerName != s.user {
		return petRow{}, errRefused
	}
	return r, err
}

func (s *play) currentPetInfo() packet {
	p := &s.career.pet
	stats := s.petStats(s.commandTime())
	return s.pet.template.petInfo(s.pet, s.selected.Name, p.hp, p.maxHP, p.xp, p.mp, p.fed, int32(p.bag.weight()), &stats)
}

func (s *play) setControlLevel(control, level int32) {
	b := s.bag()
	for i := range b {
		if b[i].ObjectID == control {
			b[i].def.petLevel = uint16(level)
			return
		}
	}
}

func (s *play) markPetContents(control int32, carrying bool) {
	b := s.bag()
	for i := range b {
		if b[i].ObjectID == control {
			b[i].def.noSale = carrying || s.game.defs[b[i].ItemID].noSale
			return
		}
	}
}

func (s *play) loadControlLevels(ctx context.Context) error {
	for _, item := range s.bag() {
		if s.game.petFor(item.ItemID) == nil {
			continue
		}
		rows, err := db.New(s.game.db).PetControls(ctx, s.selected.ObjectID)
		if err != nil {
			return err
		}
		for _, r := range rows {
			w := s.game.petFor(r.ItemID)
			if w == nil {
				return errRefused
			}
			level, _ := (petExperience{current: r.Xp}).stats(w)
			s.setControlLevel(r.ControlID, level)
			s.markPetContents(r.ControlID, r.Carrying)
		}
		break
	}
	return nil
}
