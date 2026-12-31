package interlude

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"l2solo/internal/interlude/profession/professiondb"
	"l2solo/internal/storage"
)

type athreaWorld struct {
	mu    sync.Mutex
	until time.Time
}
type trialClock struct {
	due, poison int64
	dot, retry  time.Time
	hit         bool
}

func readTrial(ctx context.Context, db storage.DBTX, id, q int32) (trialVars, error) {
	var v trialVars
	var data []byte
	err := db.QueryRowContext(ctx, "SELECT data FROM interlude_profession_vars WHERE character_id=$1 AND quest_id=$2", id, q).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return v, nil
	}
	if err != nil {
		return v, err
	}
	err = json.Unmarshal(data, &v)
	return v, err
}
func saveTrial(ctx context.Context, tx *sql.Tx, id, q int32, v trialVars) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return professiondb.New(tx).WriteVars(ctx, professiondb.WriteVarsParams{CharacterID: id, QuestID: q, Data: data})
}
func (s *play) resumeTrial(ctx context.Context) error {
	if s.game.dwarves == nil || s.game.dwarves.pages[501] == nil {
		return nil
	}
	v, err := readTrial(ctx, s.game.db, s.actor.id, 501)
	if err == nil {
		s.trial = trialClock{due: v.Due, hit: v.Hit != 0, poison: v.Poison, dot: time.Now().Add(5 * time.Second)}
	}
	return err
}
func (s *play) trialStep(x *dwarfStep, n *npc) error {
	return s.trialAt(x, n, s.commandTime())
}
func (s *play) trialAt(x *dwarfStep, n *npc, now time.Time) error {
	if s.game.dwarves == nil || s.game.dwarves.pages[x.q] == nil {
		return errRefused
	}
	p := &clanTrial{self: s.actor.id, now: now}
	x.proof = p
	world := &s.game.athrea
	if x.n == 30758 && x.q == 501 {
		world.mu.Lock()
		defer world.mu.Unlock()
		p.busy = p.now.Before(world.until)
	}
	err := s.runDwarfWith(x, func(fn func(context.Context, *storage.Queries) error) error {
		return s.exchangeTx(func(ctx context.Context, q *storage.Queries, tx *sql.Tx) error {
			// Admission, departure, offers and kills all lock the same clan.
			// Membership itself has no UPDATE grant for a row-locking SELECT.
			if id := s.actor.clan.id; id != 0 {
				c, err := q.LockClan(ctx, id)
				if err != nil {
					return err
				}
				var member int32
				if err = tx.QueryRowContext(ctx, "SELECT member FROM interlude_members WHERE member=$1 AND clan=$2", s.actor.id, id).Scan(&member); err != nil {
					return err
				}
				p.leader, p.rank = id, c.Rank
				leader := s.game.oathOnline(id)
				p.online = leader != nil && (x.q == 501 || ambitionInRange(leader, s.actor, n))
			}
			if _, err := q.LockQuestActor(ctx, storage.LockQuestActorParams{ObjectID: p.self, OwnerName: s.user}); err != nil {
				return err
			}
			var err error
			if p.leader != 0 {
				p.vars, err = readTrial(ctx, tx, p.leader, x.q)
				if err != nil {
					return err
				}
				if x.q == 501 && x.n == 30758 && p.vars.Phase == 3 {
					err = tx.QueryRowContext(ctx, "SELECT count(*) FILTER(WHERE item_id=3872)>0,count(*) FILTER(WHERE item_id=3835)>0 FROM interlude_items WHERE character_id=$1", p.leader).Scan(&p.recipe, &p.blood)
					if err != nil {
						return err
					}
				}
			}
			if !p.chief() {
				p.member, err = readTrial(ctx, tx, p.self, x.q)
				if err != nil {
					return err
				}
			}
			if x.q == 501 && (x.action == "sacrifice" || x.action == "symbol") {
				if !p.pledged() || p.rank != 3 || p.vars.Phase != 2 || p.member.Due != s.trial.due {
					return errTrialEnded
				}
				if !p.online {
					return errRefused
				}
			}
			prior, own := p.vars, p.member
			if err = fn(ctx, q); err != nil {
				return err
			}
			if p.shareClan || p.closeClan {
				if err = p.shareAmbition(ctx, tx); err != nil {
					return err
				}
			}
			if prior != p.vars {
				if err = saveTrial(ctx, tx, p.leader, x.q, p.vars); err != nil {
					return err
				}
			}
			if own != p.member {
				return saveTrial(ctx, tx, p.self, x.q, p.member)
			}
			return nil
		})
	})
	if err != nil {
		return err
	}
	if x.q == 503 {
		s.ambitionEvents(n, p)
	}
	if x.q == 501 {
		if p.chief() {
			if p.vars.Poison != s.trial.poison {
				s.trial.poison = p.vars.Poison
				s.trial.dot = p.now.Add(5 * time.Second)
				if s.trial.poison > 0 {
					if err := s.send(s.controlPackets("ROOT_MAGICALLY")...); err != nil {
						return err
					}
				}
			}
		} else if s.trial.due != p.member.Due {
			s.trial.due = p.member.Due
			s.trial.hit = p.member.Hit != 0
			s.trial.retry = time.Time{}
		}
		if p.spawn {
			world.until = time.UnixMilli(p.vars.Boxes)
			for _, at := range athreaPoints {
				s.trialSpawn(27173+int32(s.pathRoll(5)), at, world.until)
			}
		}
		if p.bingo {
			s.trialSay(n, "##########Bingo!##########")
		}
	}
	return nil
}
func (s *play) trialSay(n *npc, line string) {
	s.game.broadcast(nil, n.location(), packet{2}.ints(n.id, 0, 1000000+n.data.ID).text(line))
}
func (s *play) trialSpawn(id int32, at point, end time.Time) *npc {
	w := &s.game.spirits
	w.mu.Lock()
	defer w.mu.Unlock()
	return s.game.spawnTemporaryLocked(s.game.dwarves.summons[id], at, end)
}

var errTrialEnded = errors.New("clan offering no longer active")

func (s *play) proofTick(now time.Time) error {
	c := &s.trial
	if c.due > 0 && !now.Before(c.retry) && now.UnixMilli() >= c.due-3000 {
		for _, action := range [...]string{"sacrifice", "symbol"} {
			if action == "sacrifice" && c.hit || action == "symbol" && now.UnixMilli() < c.due {
				continue
			}
			x := &dwarfStep{q: 501, action: action}
			err := s.trialAt(x, nil, now)
			if errors.Is(err, errTrialEnded) {
				c.due = 0
				break
			}
			if errors.Is(err, errRefused) {
				c.retry = now.Add(3 * time.Second)
				break
			}
			if err != nil {
				return err
			}
			if action == "sacrifice" {
				c.hit = true
				if x.proof.strike && s.health > 0 {
					if err := s.send(s.takeDamageAt(90000, now)...); err != nil {
						return err
					}
				}
			}
		}
	}
	if c.poison > now.UnixMilli() && !now.Before(c.dot) {
		c.dot = now.Add(5 * time.Second)
		return s.send(s.takeDamageAt(20, now)...)
	}
	return nil
}
func (s *play) cureProof(item *held) error {
	if !s.ownsCharacter() || s.trial.poison <= s.commandTime().UnixMilli() || s.actor.match.Load() != nil {
		return s.send(packet{37})
	}
	err := s.exchangeTx(func(ctx context.Context, q *storage.Queries, tx *sql.Tx) error {
		if _, err := q.LockQuestActor(ctx, storage.LockQuestActorParams{ObjectID: s.actor.id, OwnerName: s.user}); err != nil {
			return err
		}
		v, err := readTrial(ctx, tx, s.actor.id, 501)
		if err != nil {
			return err
		}
		if v.Poison != s.trial.poison {
			return errRefused
		}
		if err = s.spend(ctx, q, item, 1); err != nil {
			return err
		}
		v.Poison = 0
		return saveTrial(ctx, tx, s.actor.id, 501, v)
	})
	if err == nil {
		s.trial.poison = 0
	}
	return s.exchangeResult(err)
}

// A member may leave while the statue timer is pending. Serialize departure
// with offers and kills so an old timer cannot award a new clan's symbol.
func (s *play) leaveProofClan() error {
	id, leader := s.actor.id, s.actor.clan.id
	if leader == 0 || leader == id {
		return errRefused
	}
	var released bool
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	err := s.commitExchange(ctx, func(ctx context.Context, q *storage.Queries, tx *sql.Tx) error {
		if _, err := q.LockClan(ctx, leader); err != nil {
			return err
		}
		var removed int32
		if err := tx.QueryRowContext(ctx, "DELETE FROM interlude_members WHERE member=$1 AND clan=$2 RETURNING member", id, leader).Scan(&removed); err != nil {
			return err
		}
		member, err := readTrial(ctx, tx, id, 501)
		if err != nil {
			return err
		}
		if member.Leader == leader && member.Due > 0 {
			v, err := readTrial(ctx, tx, leader, 501)
			if err != nil {
				return err
			}
			if v.Phase == 2 && member.Run == v.Run && v.offered(id) {
				v.withdraw(id)
				if err = saveTrial(ctx, tx, leader, 501, v); err != nil {
					return err
				}
			}
			// Preserve already awarded tradable items. An unfulfilled offer has
			// no item and must not remain in the journal after departure.
			if err = saveTrial(ctx, tx, id, 501, trialVars{}); err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, "UPDATE interlude_quests SET stage=0 WHERE character_id=$1 AND quest_id=501 AND stage=1", id); err != nil {
				return err
			}
			released = true
		}
		_, err = tx.ExecContext(ctx, `UPDATE interlude_quests q SET stage=0 FROM interlude_profession_vars v
 WHERE q.character_id=$1 AND q.quest_id=503 AND q.stage=1 AND v.character_id=$1 AND v.quest_id=503
 AND v.data @> jsonb_build_object('Leader',$2::integer)`, id, leader)
		return err
	})
	if err != nil {
		return err
	}
	if released {
		s.trial = trialClock{}
		s.journal[501] = 0
	}
	s.actor.ambitionDirty.Store(true)
	return nil
}
