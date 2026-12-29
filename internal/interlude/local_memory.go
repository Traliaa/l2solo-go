//go:build localdev && botworldtest

package interlude

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	pop "l2solo/internal/bots/population"
)

// Other sessions can report committed facts, never edit the bot's memory.
type localSocial struct{ events atomic.Pointer[socialBox] }
type socialFact struct {
	player int32
	kind   string
}
type socialBox struct {
	facts    chan socialFact
	overflow atomic.Bool
}

func (a *localSocial) rememberParty(other *participant, kind string) {
	if b := a.events.Load(); b != nil && &other.localSocial != a {
		select {
		case b.facts <- socialFact{other.id, kind}:
		default:
			b.overflow.Store(true)
		}
	}
}

// Capture membership under partyGuard, notify only after reward commit.
func sharedHunt(n *npc, shares []share) func() {
	if len(shares) < 2 || !ordinaryHuntMob(n) {
		return nil
	}
	var pairs [][2]*participant
	for _, m := range shares {
		if m.xp <= 0 && m.sp <= 0 || m.a.events.Load() == nil {
			continue
		}
		r := m.a.roster()
		if r == nil {
			continue
		}
		for _, other := range shares {
			if other.a != m.a && (other.xp > 0 || other.sp > 0) && other.a.roster() == r {
				pairs = append(pairs, [2]*participant{m.a, other.a})
			}
		}
	}
	if len(pairs) == 0 {
		return nil
	}
	return func() {
		for _, pair := range pairs {
			pair[0].rememberParty(pair[1], "hunted_together")
		}
	}
}

type localMemory struct {
	memory     *pop.SocialMemory
	box        *socialBox
	owner      int64
	dirty      bool
	revision   int64
	nextSearch time.Time
}

func (p *localMemory) load(ctx context.Context, s *play) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	// Only reached after loopback, non-standard port and disabled fixture checks.
	db := s.game.db
	err := ensureLocalMemory(ctx, db)
	if err != nil {
		return err
	}
	p.owner = int64(s.actor.id)
	var data []byte
	err = db.QueryRowContext(ctx, "SELECT revision,state FROM public.local_bot_relations WHERE bot=$1", p.owner).Scan(&p.revision, &data)
	if errors.Is(err, sql.ErrNoRows) {
		p.memory = pop.NewSocialMemory(p.owner)
	} else if err != nil {
		return err
	} else {
		p.memory, err = pop.LoadSocialMemory(p.owner, data)
		if err != nil {
			return err
		}
	}
	p.box = &socialBox{facts: make(chan socialFact, 128)}
	s.actor.events.Store(p.box)
	return nil
}

func (p *localMemory) record(now time.Time, player int32, kind string) {
	if p.memory.Record(now, pop.Interaction{Key: fmt.Sprintf("%s:%d:%d", kind, player, now.UnixMilli()), Bot: p.owner, Player: int64(player), Type: kind, At: now.UnixMilli()}) == "applied" {
		p.dirty = true
	}
}
func (p *localMemory) drain(now time.Time) {
	if p.box == nil {
		return
	}
	for range len(p.box.facts) {
		f := <-p.box.facts
		p.record(now, f.player, f.kind)
	}
}
func (p *localMemory) save(ctx context.Context, g *Game) error {
	if p.box.overflow.Load() {
		return errors.New("local bot social inbox overflow")
	}
	if !p.dirty {
		return nil
	}
	data, err := p.memory.Save()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	result, err := g.db.ExecContext(ctx, `INSERT INTO public.local_bot_relations AS r (bot,revision,state) VALUES($1,$2,$3)
 ON CONFLICT(bot) DO UPDATE SET revision=excluded.revision,state=excluded.state WHERE r.revision=$4`, p.owner, p.revision+1, data, p.revision)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return errors.New("local bot social memory changed concurrently")
	}
	p.revision++
	p.dirty = false
	return nil
}

func ensureLocalMemory(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS public.local_bot_relations(
 bot integer PRIMARY KEY REFERENCES public.interlude_characters(object_id) ON DELETE CASCADE,
 revision bigint NOT NULL, state bytea NOT NULL)`)
	return err
}
