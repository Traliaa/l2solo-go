package interlude

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"l2solo/internal/storage"
)

// CT0 pledgeSkillTree.xml: VASSAL, level 1, no reputation cost.
// Player.ini enables LifeCrystalNeeded.
func imperiumList() packet { return extended(0x39).ints(1, 391, 1) }

func (s *play) pledgeMaster(n *npc) bool {
	return n != nil && n == s.pageSource && subclassTeacher(n) != 0 && s.ownsCharacter() &&
		!s.managing && s.actor.clan.leader && s.actor.clan.id == s.actor.id &&
		hasBypass(s.page, fmt.Sprintf("npc_%d_learn_clan_skills", n.id))
}

func (s *play) offerImperium(n *npc) error {
	if !s.pledgeMaster(n) {
		return s.send(packet{37})
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	c, err := s.game.q.LiveClan(ctx, s.actor.id)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if c.Leader != s.actor.id || c.Rank < 5 || c.Reputation < 0 || c.Imperium {
		return s.send(packet{37})
	}
	s.trainer, s.pledgeTrainer = n.id, n
	return s.send(packet{0x8a}.ints(2, 1, 391, 1, 1, 0, 1))
}

func (s *play) learnImperium(n *npc, b []byte) error {
	if s.pledgeTrainer != n || !s.pledgeMaster(n) || le.Uint32(b[1:]) != 391 || le.Uint32(b[5:]) != 1 {
		return s.send(packet{37})
	}
	if b[0] == 0x6b {
		return s.send(packet{0x8b}.ints(391, 1, 0, 2, 1, 99, 8176, 1, 0, 50))
	}
	err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
		changed, err := q.LearnClanImperium(ctx, s.actor.id)
		if err != nil {
			return err
		}
		if changed != 1 {
			return errRefused
		}
		return s.spend(ctx, q, s.findItem(8176), 1)
	})
	if err != nil {
		return s.exchangeResult(err)
	}
	s.npcMenu = npcMenu{}
	g := s.game
	g.mu.Lock()
	for m := range g.chat {
		if m != s.actor && m.clan.id == s.actor.id {
			g.partySend(m, imperiumList())
		}
	}
	g.mu.Unlock()
	return s.send(packet{0x8e}, s.bag().list(0), imperiumList())
}
