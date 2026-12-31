package interlude

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"os"
	"time"

	"l2solo/internal/storage"
)

type motion struct {
	stairs    bool
	clickTail []point
	remaining []point
	path      []point
	start     time.Time
	dirty     bool
	fraction  float64
}

func position(c *character) point { return point{c.PosX, c.PosY, c.PosZ} }

func (s *play) advance(now time.Time) {
	if len(s.move.path) == 0 {
		return
	}
	if !now.After(s.move.start) {
		return
	}
	speed := s.speed()
	distance := s.move.fraction + now.Sub(s.move.start).Seconds()*float64(speed)
	i := int(distance)
	s.move.start = now
	s.move.fraction = distance - float64(i)
	if i <= 0 {
		return
	}
	last := len(s.move.path) - 1
	p := s.move.path[min(i, last)]
	if s.tombBlocks(position(s.selected), p, now) {
		s.move.path = nil
		s.move.remaining = nil
		return
	}
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = p.x, p.y, p.z
	if i >= last {
		s.move.path = nil
		if len(s.move.remaining) == 0 {
			s.move.clickTail = nil
		}
	} else {
		s.move.path = s.move.path[i:]
	}
}

func readPoint(b []byte) point {
	return point{int32(le.Uint32(b)), int32(le.Uint32(b[4:])), int32(le.Uint32(b[8:]))}
}

func (s *play) movement(b []byte, now time.Time) []packet {
	s.advance(now)
	c := s.selected
	from := position(c)
	reject := func() []packet {
		s.move.clickTail = nil
		s.move.path = nil
		s.move.remaining = nil
		return []packet{{0x25}, location(*c)}
	}
	switch b[0] {
	case 0x48: // ValidatePosition: never import client coordinates or heading.
		if len(b) != 21 {
			return reject()
		}
		reported := readPoint(b[1:])
		near := absDelta(reported.x, from.x) <= 96 && absDelta(reported.y, from.y) <= 96
		dz := absDelta(reported.z, from.z)
		onFoot := le.Uint32(b[17:]) == 0
		if !near || dz > 64 || !onFoot {
			// A delayed stair report can still refer to the same floor.
			// Never move to the reported point or accept another layer.
			if s.move.stairs && len(s.move.clickTail) > 0 && (len(s.move.path) > 0 || len(s.move.remaining) > 0) &&
				onFoot && near && dz <= 200 && s.game.geo.sameClickFloor(from, reported) {
				return nil
			}
			if (s.closingOn != nil || s.shieldWalk != nil || s.picking != 0) && len(s.move.path) > 0 {
				// A stale ValidatePosition is not a request to cancel a server route.
				dest := s.move.path[len(s.move.path)-1]
				return []packet{location(*c), packet{1}.ints(c.ObjectID, dest.x, dest.y, dest.z, from.x, from.y, from.z)}
			}
			s.move.clickTail = nil
			s.move.path = nil
			s.move.remaining = nil
			return []packet{location(*c)}
		}
		return nil
	case 0x01:
		if s.controlled(now, true) {
			return reject()
		}
		if len(b) != 29 || le.Uint32(b[25:]) > 1 {
			return reject()
		}
		target, origin := readPoint(b[1:]), readPoint(b[13:])
		if target == origin {
			s.move.clickTail = nil
			s.move.path = nil
			s.move.remaining = nil
			return []packet{packet{0x47}.ints(c.ObjectID, from.x, from.y, from.z, c.Heading), {0x25}}
		}
		if s.mount == 12621 {
			s.summonSpawnUntil = time.Time{}
			return s.fly(from, target, now)
		}
		destinations := s.game.geo.destinations(from, target)
		if len(destinations) == 0 {
			return reject()
		}
		s.move.clickTail = nil
		s.move.remaining = destinations
		if next := s.beginSegment(now, !s.worldBot && !s.localMapBot && le.Uint32(b[25:]) == 1); next != nil {
			s.summonSpawnUntil = time.Time{}
			return []packet{next}
		}
		return reject()
	}
	return nil
}

// Flush before releasing the account lock, including on socket close.
func (s *play) savePosition(ctx context.Context) (saveErr error) {
	if s.worldBot {
		defer func() {
			if saveErr != nil {
				s.game.botSaveFailed.Store(true)
			}
		}()
	}
	if !s.move.dirty {
		return nil
	}
	if s.mount == 12621 {
		return nil
	}
	if s.actor != nil && s.game.sepulcherEntry.stage != nil {
		s.actor.tombMove.Lock()
		defer s.actor.tombMove.Unlock()
		if s.actor.tombMoving {
			return nil
		}
	}
	s.advance(time.Now())
	s.move.path = nil
	s.move.remaining = nil
	c := s.selected
	q, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	leg, until := s.qaDionCheckpoint()
	n, err := s.game.q.SaveInterludePosition(q, storage.SaveInterludePositionParams{
		QaDionLeg: leg, QaDionUntilMs: until,
		OwnerName: s.user, ObjectID: c.ObjectID, PosX: c.PosX, PosY: c.PosY, PosZ: c.PosZ, Heading: c.Heading,
	})
	if err == nil && n != 1 {
		err = errors.New("character no longer owned")
	}
	if err != nil {
		slog.Warn("CT0 position save failed", "object_id", c.ObjectID)
		return err
	}
	s.move = motion{}
	return nil
}

// ChangeMoveType2 and RequestActionUse action 1 share the same response.
// Settle the elapsed portion at the old speed before changing modes.
func (s *play) changeSpeed(b []byte, now time.Time) packet {
	walking := s.walking
	switch {
	case len(b) == 5 && b[0] == 0x1c && le.Uint32(b[1:]) <= 1:
		walking = le.Uint32(b[1:]) == 0
	case len(b) == 10 && b[0] == 0x45 && le.Uint32(b[1:]) == 1:
		walking = !walking
	default:
		return packet{0x25}
	}
	s.advance(now)
	s.walking = walking
	var mode int32 = 1
	if walking {
		mode = 0
	}
	return packet{0x2e}.ints(s.selected.ObjectID, mode, 0)
}

func (s *play) speed() int {
	t := s.game.classes[s.selected.ClassID]
	factor := t.mods.dexAt(t.dex)
	if s.swamp {
		factor *= 0.2
	}
	if s.walking {
		return max(1, int(math.Round(float64(t.walk)*factor)))
	}
	for _, a := range s.stances {
		if a.spec.run > 0 {
			actual, _, _ := s.attributes()
			return max(1, int(math.Round(float64(actual.run)*t.mods.dexAt(t.dex))))
		}
	}
	t.run = s.penaltyRun(scaledRun(t.run, s.boosts))
	for _, h := range s.boosts {
		if h.stat == "runSpd" {
			t.run += int32(h.amount)
		}
	}
	return max(1, int(math.Round(float64(t.run)*factor)))
}

func (s *play) nextSegment(now time.Time) packet {
	return s.beginSegment(now, false)
}

func (s *play) beginSegment(now time.Time, groundClick bool) packet {
	if s.controlled(now, true) {
		s.move.remaining = nil
		return nil
	}
	from := position(s.selected)
	rerouted := false
	for len(s.move.remaining) > 0 {
		rest := s.move.remaining
		dest := rest[0]
		s.move.remaining = rest[1:]
		// Local parties often leave from the same point. Each motion owns
		// its own slice header; advance only reslices the immutable points.
		var path []point
		if groundClick {
			path = s.move.clickTail
		} else if s.writes != nil {
			path = s.writes.segment
		}
		if len(path) == 0 || path[0] != from || path[len(path)-1] != dest {
			path = s.game.geo.segment(from, dest)
			if s.writes != nil {
				s.writes.segment = path
			}
		}
		if s.worldBot && s.mount != 12621 && len(path) > 0 && !s.game.geo.huntSegmentOK(path) {
			// A clipped corner can pass the cell-centre trace, then round into a wall.
			// Retry once through cell centres, never skip an obstructed waypoint.
			if !rerouted {
				rerouted = true
				goal := dest
				rest := s.move.remaining
				if s.closingOn != nil {
					goal = s.closingOn.location()
				} else if len(rest) > 0 {
					goal = rest[len(rest)-1]
				}
				if via := s.game.geo.huntTurns(from, goal); len(via) > 0 {
					s.move.remaining = via
					continue
				}
			}
			s.move.remaining = nil
			return nil
		}
		var tail []point
		if groundClick && len(path) > 0 {
			leg := s.game.geo.clickLeg(path)
			if len(leg) > 0 {
				// Reuse the exact rounded line at the next deadline. The final
				// one-point tail also identifies an active mouse movement.
				tail = path[len(leg)-1:]
			}
			if len(tail) > 1 {
				dest = leg[len(leg)-1]
				s.move.remaining = rest
			}
			path = leg
		}
		if len(path) == 0 || s.castleBlocks(path) || s.tombBlocks(from, path[len(path)-1], now) {
			if groundClick {
				s.move.remaining = nil
				return nil
			}
			continue
		}
		angle := math.Atan2(float64(dest.y-from.y), float64(dest.x-from.x))
		s.selected.Heading = int32(math.Round(angle*32768/math.Pi)) & 65535
		stairs := groundClick && (len(tail) > 1 || len(s.move.clickTail) > 1)
		s.move = motion{stairs: stairs, clickTail: tail, path: path, remaining: s.move.remaining, start: now, dirty: true}
		return packet{1}.ints(s.selected.ObjectID, dest.x, dest.y, dest.z, from.x, from.y, from.z)
	}
	return nil
}

// Keep one owner of both packet ciphers. A waypoint deadline may expire
// between any two bytes; io.ReadFull must retain the partial frame.
type routeReader struct {
	s    *play
	idle time.Time
}

func (r routeReader) Read(buf []byte) (int, error) {
	s := r.s
	if !s.inside || len(s.game.npcs) == 0 {
		return r.readUntil(buf)
	}
	for {
		now := time.Now()
		if !now.Before(r.idle) {
			return 0, os.ErrDeadlineExceeded
		}
		s.advance(now)
		if err := s.syncNPCs(); err != nil {
			return 0, err
		}
		if err := s.tick(now); err != nil {
			return 0, err
		}
		if err := s.syncPeers(); err != nil {
			return 0, err
		}
		s.watchAnimations()
		if err := s.flushAnimations(); err != nil {
			return 0, err
		}
		end := now.Add(100 * time.Millisecond)
		if len(s.pending) > 0 && s.pending[0].at.Before(end) {
			end = s.pending[0].at
		}
		if s.auto != nil && s.ready.After(now) && s.ready.Before(end) {
			end = s.ready
		}
		if end.After(r.idle) {
			end = r.idle
		}
		n, err := (routeReader{s, end}).readUntil(buf)
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			return n, err
		}
		if n > 0 {
			return n, nil
		}
	}
}
func (r routeReader) readUntil(buf []byte) (int, error) {
	s := r.s
	for len(s.move.remaining) > 0 {
		now := time.Now()
		if !now.Before(r.idle) {
			return 0, os.ErrDeadlineExceeded
		}
		s.advance(now)
		if len(s.move.path) == 0 {
			next := s.beginSegment(now, len(s.move.clickTail) > 0)
			if next == nil {
				break
			}
			if err := s.send(next); err != nil {
				return 0, err
			}
			continue
		}
		remaining := float64(len(s.move.path)-1) - s.move.fraction
		end := now.Add(time.Duration(math.Ceil(remaining * float64(time.Second) / float64(s.speed()))))
		if !end.Before(r.idle) {
			break
		}
		if err := s.SetReadDeadline(end); err != nil {
			return 0, err
		}
		n, err := s.Read(buf)
		if errors.Is(err, os.ErrDeadlineExceeded) {
			if n > 0 {
				return n, nil
			}
			continue
		}
		return n, err
	}
	if err := s.SetReadDeadline(r.idle); err != nil {
		return 0, err
	}
	return s.Read(buf)
}
