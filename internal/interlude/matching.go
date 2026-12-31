package interlude

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"l2solo/internal/storage"
)

func (a *participant) setRoom(r *matchRoom) { a.room = r; a.inRoom.Store(r != nil) }
func (a *participant) roomFlag() byte {
	if a != nil && a.inRoom.Load() {
		return 1
	}
	return 0
}

type matchmaking struct {
	rooms  []*matchRoom
	serial int32
}
type matchRoom struct {
	id, capacity, minLevel, maxLevel, loot int32
	title                                  string
	members                                []*participant
}

func (s *play) matchRequest(ctx context.Context, b packet) error {
	op := uint16(b[0])
	b = b[1:]
	if op == 0xd0 {
		op = le.Uint16(b)
		b = b[2:]
	}
	g := s.game
	var authorized bool
	var pending *invitation
	if op == 13 || op == 14 && len(b) == 4 && le.Uint32(b) == 1 {
		leader := s.actor
		if leader == nil {
			return s.send(packet{37})
		}
		if op == 13 {
			r := leader.roster()
			if r == nil || r.members[0] != leader {
				return s.send(packet{37})
			}
		} else {
			g.mu.Lock()
			pending = s.actor.invite
			g.mu.Unlock()
			if pending == nil || pending.kind != 14 || pending.guest != s.actor {
				return s.send(packet{37})
			}
			leader = pending.leader
		}
		// Never hold Game.mu during I/O or read another session's mutable bag.
		if g.q != nil {
			queryCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			rights, err := g.q.MPCCRights(queryCtx, storage.MPCCRightsParams{ObjectID: leader.id, OwnerName: leader.owner})
			cancel()
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			authorized = err == nil && canInviteMPCC(rights)
		}
	}
	g.mu.Lock()
	// A replacement invitation must never inherit the previous result.
	ok := (pending == nil || s.actor.invite == pending) && g.match(s.actor, op, b, s.commandTime(), authorized)
	g.mu.Unlock()
	if !ok {
		return s.send(packet{37})
	}
	return nil
}
func (a *participant) matchClass() int32 {
	if v := a.view.Load(); v != nil {
		return v.class
	}
	return a.profession
}
func (a *participant) matchLevel() int32 {
	if v := a.here.Load(); v != nil {
		return v.level
	}
	return 0
}
func (g *Game) locationOf(r *matchRoom) int32 {
	m := g.restart
	if p := r.members[0].here.Load(); p != nil {
		if name, ok := m.grid[xy{(p.x >> 15) + 20, (p.y >> 15) + 18}]; ok {
			return m.bbs[name]
		}
	}
	return m.bbs["talking_island_town"]
}
func (g *Game) detail(r *matchRoom) packet {
	return packet{0x97}.ints(r.id, r.capacity, r.minLevel, r.maxLevel, r.loot, g.locationOf(r)).text(r.title)
}
func (g *Game) memberInfo(p packet, r *matchRoom, m *participant) packet {
	var role int32
	if m == r.members[0] {
		role = 1
	} else if m.roster() != nil && m.roster() == r.members[0].roster() {
		role = 2
	}
	return p.ints(m.id).text(m.name).ints(m.matchClass(), m.matchLevel(), g.locationOf(r), role)
}
func (g *Game) roomMembers(r *matchRoom, mode int32) packet {
	p := extended(14).ints(mode, int32(len(r.members)))
	for _, m := range r.members {
		p = g.memberInfo(p, r, m).ints(0)
	}
	return p
}
func (g *Game) roomList(a *participant, loc, lim int32) bool {
	p := packet{0x96}.ints(0, 0)
	var count uint32
	for _, r := range g.rooms {
		l := g.locationOf(r)
		if loc > 0 && loc != l || lim == 0 && !r.admits(a) {
			continue
		}
		p = p.ints(r.id).text(r.title).ints(l, r.minLevel, r.maxLevel, r.capacity, int32(len(r.members))).text(r.members[0].name)
		count++
		if len(p) > 65530 {
			return false
		}
	}
	if count > 0 {
		p[1] = 1
		le.PutUint32(p[5:], count)
	}
	return g.partySend(a, p)
}
func (g *Game) leaveRoom(a *participant) {
	r := a.room
	if r == nil {
		return
	}
	if a.invite != nil && a.invite.room == r {
		g.clearInvite(a, false)
	}
	a.setRoom(nil)
	g.partySend(a, extended(15))
	gone := g.memberInfo(extended(16).ints(2), r, a)
	idx := slices.Index(r.members, a)
	r.members = slices.Delete(r.members, idx, idx+1)
	if len(r.members) == 0 {
		g.rooms = slices.DeleteFunc(g.rooms, func(x *matchRoom) bool { return x == r })
		return
	}
	for _, m := range r.members {
		g.partySend(m, gone)
		if idx == 0 {
			g.partySend(m, g.memberInfo(extended(16).ints(1), r, r.members[0]))
		}
	}
}
func (r *matchRoom) admits(a *participant) bool {
	return a.matchLevel() >= r.minLevel && a.matchLevel() <= r.maxLevel
}
func (g *Game) joinRoom(a *participant, r *matchRoom) bool {
	if r == nil || a.room != nil || !r.admits(a) || len(r.members) >= int(r.capacity) {
		return false
	}
	if len(g.chat[a])+2 > cap(g.chat[a]) || !g.partySend(a, g.detail(r)) || !g.partySend(a, g.roomMembers(r, 0)) {
		return false
	}
	a.setRoom(r)
	a.waiting = false
	p := g.memberInfo(extended(16).ints(0), r, a)
	for _, m := range r.members {
		g.partySend(m, p)
	}
	r.members = append(r.members, a)
	return true
}
func (g *Game) match(a *participant, op uint16, b packet, now time.Time, authorized bool) bool {
	if a == nil || g.chat[a] == nil || a.here.Load() == nil {
		return false
	}
	g.expireInvite(a, now)
	r := a.room
	arg := func(i int) int32 { return int32(le.Uint32(b[i*4:])) }
	switch op {
	case 13, 14, 15, 38, 0xaa:
		return g.channel(a, op, b, now, authorized)
	case 0x6f:
		if len(b) != 12 {
			return false
		}
		if r != nil {
			return g.partySend(a, g.detail(r)) && g.partySend(a, g.roomMembers(r, 2))
		}
		if t := a.roster(); t != nil && t.members[0] != a {
			return false
		}
		a.waiting = true
		return g.roomList(a, arg(1), arg(2))
	case 0x70:
		if len(b) < 22 {
			return false
		}
		title, tail := readText(b[20:], 255)
		if title == "" || len(tail) != 0 || arg(1) < 1 || arg(2) < 1 || arg(3) < arg(2) || arg(4) < 0 || arg(4) > 4 {
			return false
		}
		create := arg(0) <= 0
		if create {
			if r != nil || len(g.chat[a])+2 > cap(g.chat[a]) {
				return false
			}
			members := []*participant{a}
			if t := a.roster(); t != nil {
				if t.members[0] != a {
					return false
				}
				members = slices.Clone(t.members)
			}
			if len(members) > int(arg(1)) {
				return false
			}
			for _, m := range members {
				if m.room != nil {
					return false
				}
			}
			g.serial++
			r = &matchRoom{id: g.serial, members: members}
			g.rooms = append(g.rooms, r)
			for _, m := range members {
				m.setRoom(r)
				m.waiting = false
			}
		} else if r == nil || r.id != arg(0) || r.members[0] != a || len(r.members) > int(arg(1)) {
			return false
		}
		r.capacity, r.minLevel, r.maxLevel, r.loot, r.title = arg(1), arg(2), arg(3), arg(4), title
		if create {
			return g.partySend(a, g.detail(r)) && g.partySend(a, g.roomMembers(r, 1))
		}
		for _, m := range r.members {
			g.partySend(m, g.detail(r))
		}
	case 0x71:
		if len(b) != 16 {
			return false
		}
		for _, v := range g.rooms {
			if v.id == arg(0) {
				return g.joinRoom(a, v)
			}
		}
		return false
	case 1:
		if r == nil || a != r.members[0] || len(b) != 4 {
			return false
		}
		for _, m := range r.members {
			if m.id == arg(0) && m != a && (a.roster() == nil || a.roster() != m.roster()) {
				g.leaveRoom(m)
				m.waiting = true
				return g.roomList(m, 0, m.matchLevel())
			}
		}
		return false
	case 2, 3:
		if len(b) != 8 || r == nil || r.id != arg(0) {
			return false
		}
		if op == 2 {
			if a != r.members[0] {
				return false
			}
			for len(r.members) > 0 {
				g.leaveRoom(r.members[len(r.members)-1])
			}
		} else {
			if a.roster() != nil && a.roster() == r.members[0].roster() {
				return false
			}
			g.leaveRoom(a)
		}
	case 20:
		m := g.named(b)
		if m == nil || r == nil || m.room != nil {
			return false
		}
		return g.ask(&invitation{leader: a, guest: m, kind: 21, room: r}, now, 0x34)
	case 21:
		i := a.invite
		if len(b) != 4 || arg(0) < 0 || arg(0) > 1 || i == nil || i.kind != 21 || i.guest != a {
			return false
		}
		g.clearInvite(a, false)
		return arg(0) == 0 || i.leader.room == i.room && g.joinRoom(a, i.room)
	case 22:
		if len(b) != 16 {
			return false
		}
		p := extended(0x35).ints(0, 0)
		if arg(3) != 0 {
			p[3] = 1
			var count uint32
			for m := range g.chat {
				if m != a && m.waiting && m.matchLevel() >= arg(1) && m.matchLevel() <= arg(2) {
					p = p.text(m.name).ints(m.matchClass(), m.matchLevel())
					count++
					if len(p) > 65530 {
						return false
					}
				}
			}
			le.PutUint32(p[7:], count)
		}
		return g.partySend(a, p)
	case 23:
		if len(b) != 0 {
			return false
		}
		a.waiting = false
	default:
		return false
	}
	return true
}
