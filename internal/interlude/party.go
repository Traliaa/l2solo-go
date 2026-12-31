// CT0 RequestJoinParty, RequestAnswerJoinParty, Party and PartySmallWindowAll.
package interlude

import (
	"bytes"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Membership is published as immutable snapshots under Game.mu. Only the loot
// cursor survives membership changes. Never hold Game.mu across I/O.
type partyRoster struct {
	campOrder   atomic.Pointer[bartzCampOrder] // Discarded on every membership or leader change.
	channelPool bool
	members     []*participant
	mode        int32
	cursor      *lootCursor
}
type lootCursor struct {
	mu    sync.Mutex
	index int
}
type invitation struct {
	kind          byte
	room          *matchRoom
	origin, dest  *lootCursor
	leader, guest *participant
	until         time.Time
	mode          int32
}
type partyWindow struct {
	matchFlag byte
	buffs     map[int32]*packet
	shown     *partyRoster
	last      map[int32]partyVitals
	next      time.Time
}
type partyVitals struct{ hp, maxHP, mp, maxMP, cp, maxCP, level, class int32 }

func (a *participant) roster() *partyRoster {
	if a == nil {
		return nil
	}
	return a.party.Load()
}
func (r *partyRoster) contains(id int32) bool {
	if r != nil {
		if len(r.members) > 0 {
			if ids := r.members[0].looters.Load(); ids != nil && ids.ids[id] {
				return true
			}
		}
		for _, m := range r.members {
			if m.id == id {
				return true
			}
		}
	}
	return false
}
func (g *Game) partySend(a *participant, msg packet) bool {
	if len(msg) > 65533 {
		return false
	}
	select {
	case g.chat[a] <- msg:
		return true
	default:
		return false
	}
}
func (g *Game) clearInvite(a *participant, notify bool) {
	if i := a.invite; i != nil {
		i.leader.pendingInvite.Store(false)
		i.guest.pendingInvite.Store(false)
		i.leader.invite = nil
		i.guest.invite = nil
		if notify && i.kind == 0 {
			g.partySend(i.leader, packet{0x3a}.ints(0))
		}
	}
}
func (g *Game) expireInvite(a *participant, now time.Time) {
	if a.invite != nil && !now.Before(a.invite.until) {
		g.clearInvite(a, true)
	}
}
func (g *Game) dropPartyMember(a *participant, disconnect bool) {
	if disconnect {
		g.leaveRoom(a)
		a.waiting = false
	}
	g.clearInvite(a, true)
	r := a.party.Load()
	if r == nil {
		return
	}
	defer g.updateChannel(r, a.cc)
	if len(r.members) == 2 || r.members[0] == a && !disconnect {
		for _, m := range r.members {
			m.party.Store(nil)
			g.clearInvite(m, true)
		}
		return
	}
	next := &partyRoster{mode: r.mode, cursor: r.cursor}
	for _, m := range r.members {
		if m != a {
			next.members = append(next.members, m)
		}
	}
	a.party.Store(nil)
	for _, m := range next.members {
		m.party.Store(next)
	}
}
func (g *Game) partyRequest(a *participant, b packet, now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.partyRequestLocked(a, b, now)
}

// Caller holds Game.mu across invitation validation and the response.
func (g *Game) partyRequestLocked(a *participant, b packet, now time.Time) bool {
	g.partyGuard.Lock()
	defer g.partyGuard.Unlock()
	if a == nil || g.chat[a] == nil {
		return false
	}
	g.expireInvite(a, now)
	r := a.party.Load()
	switch b[0] {
	case 0x29, 0x2c, 0xd0:
		payload := b[1:]
		if b[0] == 0xd0 {
			if len(payload) < 2 || le.Uint16(payload) != 4 {
				return false
			}
			payload = payload[2:]
		}
		name, tail := readText(payload, 16)
		if name == "" || b[0] == 0x29 && len(tail) != 4 || b[0] != 0x29 && len(tail) != 0 {
			return false
		}
		if r != nil && r.members[0] != a {
			return false
		}
		var guest *participant
		for m := range g.chat {
			if strings.EqualFold(name, m.name) && m.here.Load() != nil {
				guest = m
				break
			}
		}
		if guest == nil || guest == a {
			return false
		}
		if b[0] == 0xd0 {
			if r == nil || guest.party.Load() != r {
				return false
			}
			next := &partyRoster{members: slices.Clone(r.members), cursor: r.cursor, mode: r.mode}
			i := slices.Index(r.members, guest)
			next.members[0], next.members[i] = guest, a
			g.clearInvite(a, true)
			defer g.updateChannel(r, a.cc)
			if room := guest.room; room != nil && room == a.room && room.members[0] == a {
				idx := slices.Index(room.members, guest)
				room.members[0], room.members[idx] = guest, room.members[0]
				for _, member := range room.members {
					g.partySend(member, g.roomMembers(room, 2))
				}
			}
			for _, m := range next.members {
				m.party.Store(next)
			}
			return true
		}
		if b[0] == 0x2c {
			if r == nil || guest.party.Load() != r {
				return false
			}
			guest.rememberParty(a, "party_kicked")
			g.dropPartyMember(guest, false)
			return true
		}
		g.expireInvite(guest, now)
		if a.invite != nil || guest.invite != nil || guest.party.Load() != nil {
			return false
		}
		mode := int32(le.Uint32(tail))
		if r != nil {
			if len(r.members) >= 9 {
				return false
			}
			mode = r.mode
		}
		if mode < 0 || mode > 4 || !g.partySend(guest, packet{0x39}.text(a.name).ints(mode)) {
			return false
		}
		i := &invitation{leader: a, guest: guest, until: now.Add(15 * time.Second), mode: mode}
		a.pendingInvite.Store(true)
		guest.pendingInvite.Store(true)
		a.invite = i
		guest.invite = i
		if a.worldHunter && !guest.mapBot {
			g.beginBartzPactLocked(i, now)
		}
	case 0x2a:
		i := a.invite
		if len(b) != 5 || i == nil || i.kind != 0 || i.guest != a || le.Uint32(b[1:]) > 1 {
			return false
		}
		g.clearInvite(a, false)
		lead := i.leader
		old := lead.party.Load()
		if le.Uint32(b[1:]) == 0 || r != nil || g.chat[lead] == nil || lead.here.Load() == nil || old != nil && (old.members[0] != lead || len(old.members) >= 9) {
			if le.Uint32(b[1:]) == 0 {
				lead.rememberParty(a, "party_refused")
				a.rememberParty(lead, "party_refused")
			}
			g.partySend(lead, packet{0x3a}.ints(0))
			return true
		}
		next := &partyRoster{members: []*participant{lead}, mode: i.mode, cursor: &lootCursor{}}
		if old != nil {
			defer g.updateChannel(old, lead.cc)
			next.cursor = old.cursor
			next.members = append([]*participant(nil), old.members...)
		}
		next.members = append(next.members, a)
		for _, m := range next.members {
			m.party.Store(next)
		}
		if lead.pact != nil {
			lead.pact.joinLocked(i, next)
		}
		a.waiting = false
		lead.waiting = false
		lead.rememberParty(a, "party_formed")
		a.rememberParty(lead, "party_formed")
		g.partySend(lead, packet{0x3a}.ints(1))
		if room := lead.room; room != nil && (a.room == nil || a.room == room) {
			if a.room == nil {
				room.members = append(room.members, a)
				a.setRoom(room)
			}
			update := g.memberInfo(extended(16).ints(1), room, a)
			for _, m := range room.members {
				g.partySend(m, update)
			}
		}
	case 0x2b:
		if len(b) != 1 || r == nil {
			return false
		}
		g.dropPartyMember(a, false)
	default:
		return false
	}
	return true
}

func (s *play) partyTick(now time.Time) error {
	if err := s.receiveMeatKills(now); err != nil {
		return err
	}
	a, g := s.actor, s.game
	if a.pendingInvite.Load() {
		g.mu.Lock()
		g.expireInvite(a, now)
		g.mu.Unlock()
	}
	r := a.party.Load()
	w := &s.partyWindow
	if flag := a.roomFlag(); w.matchFlag != flag {
		if err := s.send(s.info()); err != nil {
			return err
		}
		w.matchFlag = flag
	}
	if r == nil && w.shown == nil {
		return nil
	}
	var out []packet
	changed := w.shown != r
	if changed && w.shown != nil {
		out = append(out, packet{0x50})
	}
	if r == nil {
		*w = partyWindow{matchFlag: w.matchFlag}
		return s.send(out...)
	}
	s.publishPeer()
	if len(s.boosts)+len(s.stances) > 0 || a.partyEffects.Load() != nil {
		effects := s.effects(now)
		msg := packet{0xee}.ints(0, a.id, int32(le.Uint16(effects[1:])))
		msg = append(msg, effects[3:]...)
		if prev := a.partyEffects.Load(); prev == nil || !bytes.Equal(*prev, msg) {
			a.partyEffects.Store(&msg)
		}
	}
	if changed {
		w.buffs = map[int32]*packet{}
		w.last = map[int32]partyVitals{}
	}
	all := packet{0x4e}.ints(r.members[0].id, r.mode, int32(len(r.members)-1))
	pos := packet{0xa7}.ints(int32(len(r.members)))
	for _, m := range r.members {
		v := m.view.Load()
		if v == nil {
			return nil
		}
		pos = pos.ints(m.id, v.x, v.y, v.z)
		if m == a {
			continue
		}
		h := partyVitals{v.hp, v.maxHP, v.mp, v.maxMP, v.currentCP, v.cp, v.level, v.class}
		if changed || h != w.last[m.id] {
			body := packet{}.ints(m.id).text(m.name).ints(h.cp, h.maxCP, h.hp, h.maxHP, h.mp, h.maxMP, h.level, h.class)
			if changed {
				all = append(all, body...).ints(0, v.race)
			} else {
				out = append(out, append(packet{0x52}, body...))
			}
			w.last[m.id] = h
		}
	}
	if changed {
		out = append(out, all)
		w.shown = r
	}
	for _, m := range r.members {
		if m != a {
			if msg := m.partyEffects.Load(); msg != nil && w.buffs[m.id] != msg {
				w.buffs[m.id] = msg
				out = append(out, *msg)
			}
		}
	}
	if changed || !now.Before(w.next) {
		out = append(out, pos)
		w.next = now.Add(12 * time.Second)
	}
	if len(out) == 0 {
		return nil
	}
	return s.send(out...)
}
