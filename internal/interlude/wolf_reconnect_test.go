package interlude

import (
	"context"
	"testing"
	"time"
)

// Pet.storeMe restores current HP/MP, and storeEffect freezes remaining
// duration by control object. Simulate time offline without sleeping.
func checkWolfReconnect(t *testing.T, s *play, collar int32, login func() *play) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx, db := s.ctx, s.game.db
	pro := s.career != nil
	now := time.Now()
	hp := checkStoredWolf(t, s, collar) - 7
	var mp int32
	var h herbEffect
	if pro {
		mp = s.career.pet.mp - 3
		must(s.damageDuelPet(nil, now, 7))
		must(s.changePet(func(r *petRow) error { r.Mp -= 3; return nil }))
		h = s.game.effectCatalog()[[2]int32{5196, 2}]
		if h.id != 5196 || h.duration <= 0 {
			t.Fatal("missing wolf debuff fixture")
		}
		h.until = now.Add(h.duration / 2)
		q := &s.career.pet.actor.shields
		q.mu.Lock()
		q.enqueue(now, shieldDelivery{herbEffect: h})
		q.mu.Unlock()
		must(s.tickPetArea(now))
	} else {
		s.damageCompanion(7)
		s.companion.mp -= 3
		mp = s.companion.mp
		must(s.persistPet(now, true))
	}
	verify := func() {
		t.Helper()
		if checkStoredWolf(t, s, collar) != hp {
			t.Fatal("lost wolf injury")
		}
		var stored int32
		must(db.QueryRowContext(ctx, "SELECT mp FROM interlude_profession_pets WHERE control_id=$1 AND active", collar).Scan(&stored))
		live := s.companion.mp
		if pro {
			live = s.career.pet.mp
		}
		if mp <= 0 || live != mp || stored != mp {
			t.Fatal("wolf MP", live, stored, mp)
		}
	}
	verify()
	for _, disconnect := range []bool{true, false} {
		start := time.Now().UnixMilli()
		if disconnect {
			canceled, cancel := context.WithCancel(ctx)
			s.ctx = canceled
			cancel()
			s.leave()
		} else {
			must(s.process(ctx, packet{0x45}.ints(19, 0).bytes(0)))
			if s.pet.id != 0 {
				t.Fatal("dismiss failed")
			}
		}
		var remaining int64
		if pro {
			var paused, until int64
			must(db.QueryRowContext(ctx, `UPDATE interlude_profession_pet_skills
 SET paused_ms=paused_ms-120000,until_ms=until_ms-120000
 WHERE control_id=$1 AND skill_id=$2 AND skill_rank=$3 AND paused_ms>0
 RETURNING paused_ms+120000,until_ms+120000`, collar, h.id, h.level).Scan(&paused, &until))
			remaining = until - paused
			if paused < start || paused > time.Now().UnixMilli() || until != h.until.UnixMilli() || remaining <= 0 {
				t.Fatal("incorrect pause", paused, until, h.until)
			}
		}
		resume := time.Now().UnixMilli()
		if disconnect {
			s = login()
		} else {
			must(s.process(ctx, packet{0x14}.ints(collar, 0)))
		}
		verify()
		if pro {
			p := &s.career.pet
			live := p.ailments[h.group]
			var end int64
			must(db.QueryRowContext(ctx, "SELECT until_ms FROM interlude_profession_pet_skills WHERE control_id=$1 AND skill_id=$2 AND paused_ms=0", collar, h.id).Scan(&end))
			if len(p.ailments) != 1 || !p.effects[h.id].IsZero() || live.id != h.id || live.level != h.level || live.amount != h.amount || live.until.UnixMilli() != end || end < resume+remaining || end > time.Now().UnixMilli()+remaining {
				t.Fatal("wrong resumed penalty", live.id, live.level, live.until, end, remaining)
			}
			h = live
		}
	}
	if pro {
		must(s.tickPetArea(h.until))
		must(s.dismissPet())
		must(s.process(ctx, packet{0x14}.ints(collar, 0)))
		verify()
		var rows int
		must(db.QueryRowContext(ctx, "SELECT count(*) FROM interlude_profession_pet_skills WHERE control_id=$1 AND skill_id=$2", collar, h.id).Scan(&rows))
		if rows != 0 || len(s.career.pet.ailments) != 0 || len(s.career.pet.effects) != 0 {
			t.Fatal("expired penalty restored")
		}
	}
}
