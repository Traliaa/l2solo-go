package interlude

import (
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"l2solo/internal/storage"
)

// Game.mu owns requests, rooms and channel rosters. Combat readers only see
// immutable snapshots. XP is pooled, inventory turns remain party-local.
type matchState struct {
	inRoom  atomic.Bool
	cc      *commandChannel
	looters atomic.Pointer[channelView]
	room    *matchRoom
	waiting bool
}
type commandChannel struct {
	groups    []*partyRoster
	commander atomic.Int32
}
type channelView struct {
	channel *commandChannel
	ids     map[int32]bool
	pool    partyRoster
}

func extended(id uint16) packet { return packet{0xfe}.short(id) }
func (c *commandChannel) each(f func(*participant)) {
	for _, r := range c.groups {
		for _, m := range r.members {
			f(m)
		}
	}
}
func (c *commandChannel) info() packet {
	n := 0
	for _, r := range c.groups {
		n += len(r.members)
	}
	p := extended(0x30).text(c.groups[0].members[0].name).ints(0, int32(n), int32(len(c.groups)))
	for _, r := range c.groups {
		m := r.members[0]
		p = p.text(m.name).ints(m.id, int32(len(r.members)))
	}
	return p
}
func (g *Game) closeCC(m *participant) {
	if m.invite != nil && m.invite.kind == 14 {
		g.clearInvite(m, false)
	}
	m.cc = nil
	m.looters.Store(nil)
	g.partySend(m, extended(0x26))
}
func (g *Game) syncCC(c *commandChannel) {
	if len(c.groups) < 2 {
		c.each(g.closeCC)
		c.groups = nil
		return
	}
	c.commander.Store(c.groups[0].members[0].id)
	view := &channelView{channel: c, ids: map[int32]bool{}}
	view.pool.channelPool = true
	c.each(func(m *participant) { view.ids[m.id] = true; view.pool.members = append(view.pool.members, m) })
	c.each(func(m *participant) {
		if m.cc == nil {
			g.partySend(m, extended(0x25))
		}
		m.cc = c
		m.looters.Store(view)
	})
}

// Rebind the party after a join, exit, disconnect or transfer of leadership.
func (g *Game) updateChannel(old *partyRoster, c *commandChannel) {
	if c == nil {
		return
	}
	var next *partyRoster
	for _, a := range old.members {
		if r := a.roster(); r != nil && r.cursor == old.cursor {
			next = r
		} else {
			g.closeCC(a)
		}
	}
	i := slices.Index(c.groups, old)
	if i < 0 {
		return
	}
	if next == nil {
		c.groups = slices.Delete(c.groups, i, i+1)
	} else {
		c.groups[i] = next
	}
	g.syncCC(c)
}
func (g *Game) removeCC(c *commandChannel, r *partyRoster) {
	i := slices.Index(c.groups, r)
	if i < 0 {
		return
	}
	for _, a := range r.members {
		g.closeCC(a)
	}
	c.groups = slices.Delete(c.groups, i, i+1)
	g.syncCC(c)
}
func (g *Game) groupChat(a *participant, kind int32, msg packet) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	send := func(m *participant) {
		if a != m {
			g.partySend(m, msg)
		}
	}
	if kind == 14 && a.room != nil {
		for _, m := range a.room.members {
			send(m)
		}
		return true
	}
	if a.cc == nil {
		return false
	}
	if kind == 15 && a.cc.groups[0].members[0] == a || kind == 16 && a.roster().members[0] == a {
		a.cc.each(send)
		return true
	}
	return false
}
func (g *Game) named(b packet) *participant {
	name, tail := readText(b, 16)
	if name == "" || len(tail) != 0 {
		return nil
	}
	for m := range g.chat {
		if strings.EqualFold(m.name, name) && m.here.Load() != nil {
			return m
		}
	}
	return nil
}
func (g *Game) ask(i *invitation, now time.Time, op uint16) bool {
	a, b := i.leader, i.guest
	g.expireInvite(b, now)
	if a == b || a.invite != nil || b.invite != nil || !g.partySend(b, extended(op).text(a.name)) {
		return false
	}
	i.until = now.Add(15 * time.Second)
	a.invite = i
	b.invite = i
	a.pendingInvite.Store(true)
	b.pendingInvite.Store(true)
	return true
}

// RequestExAskJoinMPCC and ClanMember.calculatePledgeClass. For a non-leader
// in the main unit, level 7 gives rank 4 and level 8 gives rank 5. Nobles
// (including heroes) are at least rank 5 even without a clan.
func canInviteMPCC(r storage.MPCCRightsRow) bool {
	baronOrHigher := r.Noble || r.ClanLevel >= 8
	return r.ClanLeader && r.ClanLevel >= 5 || r.Guide || baronOrHigher && r.Imperium
}

func (g *Game) channel(a *participant, op uint16, b packet, now time.Time, authorized bool) bool {
	g.partyGuard.Lock()
	defer g.partyGuard.Unlock()
	r, c := a.roster(), a.cc
	if r == nil {
		return false
	}
	leader := r.members[0] == a
	commander := c != nil && c.groups[0] == r && leader
	switch op {
	case 13:
		if !leader || c != nil && !commander || !authorized {
			return false
		}
		other := g.named(b).roster()
		if other == nil || other == r || other.members[0].cc != nil {
			return false
		}
		return g.ask(&invitation{kind: 14, leader: a, guest: other.members[0], origin: r.cursor, dest: other.cursor}, now, 0x27)
	case 14:
		i := a.invite
		if len(b) != 4 || le.Uint32(b) > 1 || i == nil || i.kind != 14 || i.guest != a {
			return false
		}
		g.clearInvite(a, false)
		if le.Uint32(b) == 0 {
			return true
		}
		src := i.leader.roster()
		if !authorized || !leader || c != nil || r.cursor != i.dest || src == nil || src.cursor != i.origin || src.members[0] != i.leader {
			return false
		}
		ch := i.leader.cc
		if ch == nil {
			ch = &commandChannel{groups: []*partyRoster{src}}
		} else if ch.groups[0] != src {
			return false
		}
		ch.groups = append(ch.groups, r)
		g.syncCC(ch)
	case 15:
		m := g.named(b)
		if !commander || m == nil || m.cc != c || m.roster() == r {
			return false
		}
		g.removeCC(c, m.roster())
	case 38:
		if c == nil || len(b) != 4 {
			return false
		}
		for _, t := range c.groups {
			if t.members[0].id == int32(le.Uint32(b)) {
				p := extended(0x4a).ints(int32(len(t.members)))
				for _, m := range t.members {
					p = p.text(m.name).ints(m.id, m.matchClass())
				}
				return g.partySend(a, p)
			}
		}
		return false
	case 0xaa:
		if c == nil || len(b) != 4 {
			return false
		}
		switch le.Uint32(b) {
		case 97:
			return g.partySend(a, c.info())
		case 96:
			if !leader {
				return false
			}
			g.removeCC(c, r)
		case 93:
			if !commander {
				return false
			}
			c.each(g.closeCC)
			c.groups = nil
		default:
			return false
		}
	default:
		return false
	}
	return true
}

// Attackable.reduceCurrentHp checks the first qualifying channel. Simulate
// CommandChannelTimer's ten-second cadence without a goroutine per boss.
type raidClaim struct {
	channel    *commandChannel
	last, next time.Time
}

const raidPrivilege = 900 * time.Second

func (c *raidClaim) owner(now time.Time) int32 {
	if c.channel == nil {
		return 0
	}
	if !now.Before(c.next) {
		checked := c.next.Add((now.Sub(c.next) / (10 * time.Second)) * 10 * time.Second)
		if checked.Sub(c.last) > raidPrivilege {
			*c = raidClaim{}
			return 0
		}
		c.next = checked.Add(10 * time.Second)
	}
	return c.channel.commander.Load()
}
func (c *raidClaim) hit(now time.Time, v *channelView) {
	if v == nil || len(v.ids) < 45 {
		return
	}
	c.owner(now)
	if c.channel == nil {
		c.channel = v.channel
		c.next = now.Add(10 * time.Second)
	}
	if c.channel == v.channel {
		c.last = now
	}
}
func (v *pile) protected(now time.Time) bool {
	if v.raidDrop {
		return now.Sub(v.at) < raidPrivilege
	}
	return now.Sub(v.at) < 15*time.Second
}
