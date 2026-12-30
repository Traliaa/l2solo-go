package interlude

import (
	"io"
	"sync"
	"sync/atomic"
	"time"

	"l2solo/internal/combatview"
)

// Only observer animations may be shed. The owner gets the original
// combat and progression packets synchronously. HP, death, targeting and chat never use this queue.
const animationLimit = 4096

type animation struct {
	recipient   *participant
	matchTarget *matchSeat
	targetLife  uint64
	other       *npc
	player      *participant
	mob         *npc
	guardPet    int32
	generation  uint64
	at          time.Time
	msg, launch packet
	targets     []*npc
}

type spectator struct {
	sector combatview.Sector
	group  *animationLog
	cursor uint64
}

// The log stores one reference per attack per occupied sector. All fields,
// including the per-session cursors, are protected by animationHub.mu.
type animationLog struct {
	events          []*animation
	first           int
	end             uint64
	readers, unread int
}

func (l *animationLog) add(e *animation) {
	if len(l.events) < animationLimit {
		l.events = append(l.events, e)
	} else {
		l.events[l.first] = e
		l.first = (l.first + 1) % animationLimit
	}
	l.end++
	l.unread = l.readers
}

func (q *spectator) acknowledge() {
	l := q.group
	if l.end == q.cursor {
		return
	}
	q.cursor = l.end
	l.unread--
	if l.unread == 0 {
		clear(l.events)
		l.events = l.events[:0]
		l.first = 0
	}
}

type animationHub struct {
	mu      sync.Mutex
	groups  map[combatview.Sector]*animationLog
	dropped atomic.Uint64
}

func sectorAt(p point) combatview.Sector { return combatview.Compact(p.x, p.y, p.z) }

func (h *animationHub) detach(q *spectator) {
	if q.group == nil {
		return
	}
	q.acknowledge()
	q.group.readers--
	if q.group.readers == 0 {
		delete(h.groups, q.sector)
	}
	*q = spectator{}
}

func (s *play) watchAnimations() {
	q := &s.spectator
	key := sectorAt(position(s.selected))
	if q.group != nil && q.sector == key {
		return
	}
	h := &s.game.animations
	h.mu.Lock()
	defer h.mu.Unlock()
	h.detach(q)
	if h.groups == nil {
		h.groups = make(map[combatview.Sector]*animationLog)
	}
	l := h.groups[key]
	if l == nil {
		l = &animationLog{}
		h.groups[key] = l
	}
	l.readers++
	*q = spectator{sector: key, group: l, cursor: l.end}
}

func (s *play) stopAnimations() {
	if s.spectator.group == nil {
		return
	}
	h := &s.game.animations
	h.mu.Lock()
	h.detach(&s.spectator)
	h.mu.Unlock()
}

// msg is the finished immutable Attack payload. Never share encrypted bytes.
func (s *play) observeAttack(n *npc, a, b point, msg packet) {
	s.queueAttack(n, nil, a, b, msg)
}
func (s *play) queueAttack(n, other *npc, a, b point, msg packet) {
	if n == nil || s.actor == nil || len(msg) == 0 || msg[0] != 5 {
		return
	}
	s.queueVisualAt(a, b, &animation{mob: n, other: other, msg: msg})
}

func (s *play) queueVisual(msg, launch packet, n *npc, recipient *participant) {
	at := position(s.selected)
	s.queueVisualAt(at, at, &animation{mob: n, recipient: recipient, msg: msg, launch: launch})
}

func (s *play) queueVisualAt(a, b point, e *animation) {
	msg, other := e.msg, e.other
	v := s.actor.view.Load()
	if other == nil && (v == nil || v.dead) {
		return
	}
	// An isolated hunter can travel well beyond the compact arena sectors.
	// Use only occupied peer sectors, once per sector. The receiver still
	// verifies both endpoints and the session generation at delivery.
	var audience map[combatview.Sector]struct{}
	// Ranged skills can cross more than one 64-unit sector.
	if (msg[0] != 5 && len(s.peers) > 0) || s.worldBot || s.writes != nil && s.writes.solo != nil {
		audience = make(map[combatview.Sector]struct{})
		peers := s.peers
		if !s.worldBot && msg[0] == 5 {
			peers = s.nearbyPeers()
		}
		for _, peer := range peers {
			if peer.view != nil {
				audience[sectorAt(peer.view.point)] = struct{}{}
			}
		}
	}
	h := &s.game.animations
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.groups) == 0 {
		return
	}
	e.player, e.at = s.actor, time.Now()
	if other == nil {
		e.generation = v.generation
	}
	add := func(key combatview.Sector) {
		if l := h.groups[key]; l != nil {
			l.add(e)
		}
	}
	if audience != nil {
		for key := range audience {
			add(key)
		}
		return
	}
	combatview.Visit(sectorAt(a), sectorAt(b), add)
}

type animationBuffer struct {
	events []*animation
	frame  []byte
}

var animationBuffers = sync.Pool{New: func() any { return new(animationBuffer) }}

func (h *animationHub) take(q *spectator) *animationBuffer {
	h.mu.Lock()
	defer h.mu.Unlock()
	l := q.group
	if l == nil || l.end == q.cursor {
		return nil
	}
	scratch := animationBuffers.Get().(*animationBuffer)
	n := l.end - q.cursor
	if n > uint64(len(l.events)) {
		h.dropped.Add(n - uint64(len(l.events)))
		n = uint64(len(l.events))
	}
	start := (l.first + len(l.events) - int(n)) % len(l.events)
	head := min(len(l.events)-start, int(n))
	scratch.events = append(scratch.events[:0], l.events[start:start+head]...)
	scratch.events = append(scratch.events, l.events[:int(n)-head]...)
	q.acknowledge()
	return scratch
}

// The receiver owns its cipher. Seal each CT0 packet separately and coalesce
// the resulting frames into one write outside the registry lock.
func (s *play) flushAnimations() error {
	scratch := s.game.animations.take(&s.spectator)
	if scratch == nil {
		return nil
	}
	defer animationBuffers.Put(scratch)
	events := scratch.events
	cutoff := time.Now().Add(-time.Second)
	buf := scratch.frame[:0]
	for _, e := range events {
		if e.player == s.actor || e.at.Before(cutoff) {
			continue
		}
		// A death packet may already have reached this observer in tick.
		if e.mob != nil {
			if s.visible[e.mob.id] != e.mob {
				continue
			}
			if hp, known := s.hp[e.mob.id]; known && (hp == 0 || hp < 0 && e.targets != nil) {
				continue
			}
		}
		if r := e.recipient; r != nil {
			if e.matchTarget != nil && !s.visibleMatchTarget(e) {
				continue
			}
			if r.master != nil {
				if !s.visibleFarmPet(r) {
					continue
				}
			} else if r == s.actor {
				// Standalone launches are delivered by the effect inbox.
				if e.msg[0] == 0x76 {
					continue
				}
			} else if target := s.peers[r.id]; target.actor != r || target.view == nil || target.view.dead {
				continue
			}
		}
		if e.other != nil {
			if s.visible[e.other.id] != e.other {
				continue
			}
		} else {
			peer := s.peers[e.player.id]
			if peer.actor != e.player || peer.view == nil || peer.view.generation != e.generation || peer.view.dead {
				continue
			}
			current := e.player.view.Load()
			if current == nil || current.generation != e.generation || current.dead {
				continue
			}
			if id := e.guardPet; id != 0 && (peer.view.pet.id != id || current.pet.id != id || peer.view.petDead || current.petDead) {
				continue
			}
			// Attack may reference the owner's temporary pet in either direction.
			if len(e.msg) >= 9 && e.msg[0] == 5 {
				src, dst := int32(le.Uint32(e.msg[1:])), int32(le.Uint32(e.msg[5:]))
				if !visiblePetEndpoint(src, peer.view, current) || !visiblePetEndpoint(dst, peer.view, current) {
					continue
				}
			}
		}
		for _, msg := range [...]packet{e.msg, s.visibleLaunch(e)} {
			if msg == nil {
				continue
			}
			buf = le.AppendUint16(buf, uint16(len(msg)+2))
			start := len(buf)
			buf = append(buf, msg...)
			if s.out[15] != 0 {
				s.out.apply(buf[start:], true)
			}
		}
	}
	clear(events)
	scratch.frame = buf[:0]
	if len(buf) == 0 {
		return nil
	}
	n, err := s.Write(buf)
	if err == nil && n != len(buf) {
		return io.ErrShortWrite
	}
	return err
}

func visiblePetEndpoint(id int32, known, current *peerView) bool {
	if id < 0x28000000 || id >= 0x29000000 {
		return true
	}
	return known.pet.id == id && current.pet.id == id && !known.petDead && !current.petDead
}

// Keep the shared event immutable. A viewer can know fewer NPCs than the
// caster, or already know a different spawn with the same object ID.
func (s *play) visibleLaunch(e *animation) packet {
	for i, n := range e.targets {
		if hp, known := s.hp[n.id]; s.visible[n.id] == n && (!known || hp > 0) {
			continue
		}
		out := make(packet, 17+4*i, len(e.launch))
		copy(out, e.launch)
		for _, other := range e.targets[i+1:] {
			if hp, known := s.hp[other.id]; s.visible[other.id] == other && (!known || hp > 0) {
				out = out.ints(other.id)
			}
		}
		le.PutUint32(out[13:], uint32((len(out)-17)/4))
		return out
	}
	return e.launch
}

// Validate both the current publication and the observer's last known object.
// A replacement summon or a new match must not inherit a queued cast.
func (s *play) visibleMatchTarget(e *animation) bool {
	r := e.recipient
	current := r.view.Load()
	if current == nil || current.dead || current.generation != e.targetLife || current.seat != e.matchTarget || r.match.Load() != e.matchTarget || e.matchTarget.opponent != e.player {
		return false
	}
	known := current
	if r != s.actor {
		p := s.peers[r.id]
		if p.actor != r || p.view == nil || p.view.generation != e.targetLife {
			return false
		}
		known = p.view
	}
	id := int32(le.Uint32(e.msg[5:]))
	return id == r.id || known.pet.id == id && current.pet.id == id && !known.petDead && !current.petDead && !known.pet.dead && !current.pet.dead
}
