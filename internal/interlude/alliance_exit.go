package interlude

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"l2solo/internal/storage"
)

type allyLeftNotice struct{ clan string }

func (allyLeftNotice) Error() string { return "clan recently left an alliance" }

func (s *play) allyResult(err error) error {
	var left allyLeftNotice
	if errors.As(err, &left) {
		return s.send(packet{0x64}.ints(761, 1, 0).text(left.clan))
	}
	var reason allyRefusal
	if errors.As(err, &reason) {
		return s.send(packet{0x64}.ints(int32(reason), 0))
	}
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, errRefused) {
		return s.send(packet{37})
	}
	return err
}

// Only the founder's creation is blocked by dissolution. An expelled clan
// cannot join, but may found its own alliance if otherwise eligible.
func checkAllyPenalty(ctx context.Context, q *storage.Queries, root, guest int32) error {
	active := func(id int32) (int32, error) {
		kind, err := q.ActiveAllyPenalty(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, nil
		}
		return kind, err
	}
	kind, err := active(root)
	if err != nil {
		return err
	}
	var target int32
	if root != guest {
		target, err = active(guest)
		if err != nil {
			return err
		}
	}
	reason := allyPenaltyRestriction(root == guest, kind, target)
	if reason == 761 {
		c, err := q.LiveClan(ctx, guest)
		if err != nil {
			return err
		}
		return allyLeftNotice{c.Name}
	}
	if reason != 0 {
		return reason
	}
	return nil
}

// SiegeZone.onEnter sets ZoneId.SIEGE before checking registration.
// The combat tick may not have run after login, entry or a phase change.
// Read the live phase without syncCastle's movement and targeting effects.
func (s *play) allySiegeZone() (bool, error) {
	if f := s.actor.field.Load(); f != nil && !f.retired.Load() && s.inSiege(f) {
		return true, nil
	}
	if m := s.game.gludio; m != nil {
		p := position(s.selected)
		if !insideAreas(m.Zone)(p.x, p.y, p.z) {
			return false, nil
		}
		// refreshCastle snapshots the live phase under siege.mu. A phase
		// switch after unlocking can retire that pointer without ending
		// the siege. Use the snapshot with the zone check above.
		current, err := s.refreshCastle(s.commandTime())
		return current != nil, err
	}
	f := s.battlefield
	return f != nil && !f.retired.Load() && s.inSiege(f), nil
}

func (s *play) allyExitRequest(b []byte) error {
	var name string
	if b[0] == 0x85 {
		var tail []byte
		name, tail = readText(b[1:], 16)
		if !clanName.MatchString(name) || tail == nil || len(tail) != 0 {
			return s.send(packet{37})
		}
	} else if len(b) != 1 {
		return s.send(packet{37})
	}
	a := s.actor
	root := a.allyID.Load()
	var inSiege bool
	if b[0] == 0x86 && root != 0 && a.clan.id == root && a.clan.leader {
		var err error
		inSiege, err = s.allySiegeZone()
		if err != nil {
			return err
		}
	}
	if reason := allyExitPermission(b[0], a.clan.id, root, a.clan.leader, inSiege); reason != 0 {
		return s.allyResult(reason)
	}
	if err := s.detachAlliance(b[0], root, name); err != nil {
		return s.allyResult(err)
	}
	s.publishPeer()
	id := map[byte]int32{0x84: 519, 0x85: 521, 0x86: 523}[b[0]]
	if err := s.send(packet{0x64}.ints(id, 0), s.info()); err != nil {
		return err
	}
	return s.sendRoster()
}

func (s *play) detachAlliance(op byte, root int32, name string) error {
	g, a := s.game, s.actor
	g.allyMu.Lock()
	defer g.allyMu.Unlock()
	if a.allyID.Load() != root {
		return errRefused
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	var removed []int32
	err := s.commitExchange(ctx, func(ctx context.Context, q *storage.Queries, _ *sql.Tx) error {
		c, err := q.LockClan(ctx, root)
		if err != nil {
			return err
		}
		if c.Alliance != root {
			return errRefused
		}
		var target int32
		switch op {
		case 0x84:
			if a.id == root {
				return errRefused
			}
			target = a.id
		case 0x85:
			if a.id != root {
				return errRefused
			}
			target, err = q.AllianceClanByName(ctx, name)
			if errors.Is(err, sql.ErrNoRows) {
				return allyRefusal(474)
			}
			if err != nil {
				return err
			}
			if target == root {
				return allyRefusal(471)
			}
		case 0x86:
			if a.id != root {
				return errRefused
			}
		default:
			return errRefused
		}
		removed, err = q.DetachAllyClans(ctx, storage.DetachAllyClansParams{Root: root, Target: target, Actor: a.id})
		if err != nil {
			return err
		}
		if len(removed) == 0 {
			return allyRefusal(473)
		}
		now := time.Now()
		save := func(id, kind int32) error {
			return q.SaveAllyPenalty(ctx, storage.SaveAllyPenaltyParams{Clan: id, Kind: kind, ExpiresAt: allyPenaltyEnd(now, kind)})
		}
		switch op {
		case 0x84:
			return save(target, allyLeft)
		case 0x85:
			if err = save(root, allyExpeller); err != nil {
				return err
			}
			return save(target, allyExpelled)
		}
		for _, id := range removed {
			if id != root {
				if err = q.ClearAllyPenalty(ctx, id); err != nil {
					return err
				}
			}
		}
		if _, err = q.RemoveAlliance(ctx, root); err != nil {
			return err
		}
		return save(root, allyDissolved)
	})
	if err != nil {
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	for p := range g.chat {
		if p.clan.id == root && op != 0x84 {
			clearAllyInvite(p)
		}
		for _, id := range removed {
			if p.clan.id != id {
				continue
			}
			p.allyID.store(0, 0)
			if p != a {
				p.allyRefresh.Store(true)
			}
			clearAllyInvite(p)
			if op == 0x86 && p != a {
				g.notifyLocked(p, packet{0x64}.ints(523, 0))
			}
			break
		}
		if p != a && p.allyID.Load() == root {
			p.allyRefresh.Store(true)
		}
	}
	return nil
}
