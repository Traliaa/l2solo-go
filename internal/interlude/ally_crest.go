package interlude

import (
	"context"
	"database/sql"
	"errors"

	"time"

	"golang.org/x/time/rate"

	"l2solo/internal/storage"
)

func (s *play) requestAllyCrest(b []byte) error {
	if len(b) != 5 || s.actor == nil {
		return s.send(packet{37})
	}
	id := int32(le.Uint32(b[1:]))
	if id <= 0 {
		return s.send(allyCrestPacket(id, nil))
	}
	// A player entering a crowded town can request many textures at once.
	if s.crestReads == nil {
		s.crestReads = rate.NewLimiter(16, 128)
	}
	if !s.crestReads.Allow() {
		return s.send(packet{37})
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	image, err := s.game.q.AllianceCrest(ctx, id)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return s.send(allyCrestPacket(id, image))
}

func (s *play) setAllyCrest(b []byte) error {
	image, large := parseAllyCrest(b)
	if large {
		return s.send(packet{0x64}.ints(476, 0))
	}
	if image == nil || !s.ownsCharacter() {
		return s.send(packet{37})
	}
	a := s.actor
	root, current := a.allyID.snapshot()
	if !canSetAllyCrest(a.id, a.clan.id, root, a.clan.leader) {
		return s.send(packet{0x64}.ints(464, 0))
	}
	if len(image) == 0 && current == 0 {
		return nil
	}
	if s.crestWrites == nil {
		s.crestWrites = rate.NewLimiter(1, 4)
	}
	if !s.crestWrites.Allow() {
		return s.send(packet{37})
	}
	if err := s.writeAllyCrest(image); err != nil {
		return s.allyResult(err)
	}
	return s.finishAlliance(a, nil)
}

func (s *play) writeAllyCrest(image []byte) error {
	g, root := s.game, s.actor.id
	g.allyMu.Lock()
	defer g.allyMu.Unlock()
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	var crest int32
	err := s.commitExchange(ctx, func(ctx context.Context, q *storage.Queries, _ *sql.Tx) error {
		c, err := q.LockClan(ctx, root)
		if err != nil {
			return err
		}
		if c.Alliance != root {
			return errRefused
		}
		live, err := q.LiveClan(ctx, root)
		if err != nil {
			return err
		}
		if live.Leader != root {
			return errRefused
		}
		if len(image) == 0 {
			return q.DeleteAllianceCrest(ctx, root)
		}
		crest, err = q.SaveAllianceCrest(ctx, storage.SaveAllianceCrestParams{Leader: root, Image: image})
		return err
	})
	if err != nil {
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	for p := range g.chat {
		if p.allyID.Load() == root {
			p.allyID.store(root, crest)
			if p != s.actor {
				p.allyRefresh.Store(true)
			}
		}
	}
	return nil
}
