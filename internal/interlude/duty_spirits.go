package interlude

import (
	"sync"
	"time"

	q "l2solo/internal/interlude/quest212"
)

// Temporary NPCs are shared by all sessions. The static spawn index is
// immutable after pack loading. Never hold this lock across a database call.
type dutySpirits struct {
	evert      *npc
	unlock     time.Time
	mimyu      *npc
	mimyuIndex int
	mu         sync.Mutex
	next       int32
	live       map[*npc]time.Time
	toma       *npc
	tomaUntil  time.Time
}

func (g *Game) spawnDuty(o q.Outcome, where point, now time.Time) {
	g.spirits.mu.Lock()
	defer g.spirits.mu.Unlock()
	g.spawnDutyLocked(o, where, now)
}
func (g *Game) spawnDutyLocked(o q.Outcome, where point, now time.Time) {
	g.spawnTemporaryLocked(g.duty.spirits[o.Spawn], where, now.Add(o.Lifetime))
}
func (g *Game) spawnTemporaryLocked(d *npcData, where point, end time.Time) *npc {
	n := &npc{data: d, point: where}
	if n.monster() {
		n.maxHP = int32(float64(float32(d.Stats.HP.Value)) * g.mods.conAt(d.Stats.Con))
		n.hp = n.maxHP
	}
	w := &g.spirits
	if w.live == nil {
		w.live = map[*npc]time.Time{}
	}
	w.next++
	n.id = 0x28000000 + w.next
	w.live[n] = end
	return n
}

// Expired summons are always hidden. Keep only the registry entry for a
// pending trial hit, so careerOwns can still check its original timestamp.
// Never wait for the combat lock while holding the registry lock.
func (w *dutySpirits) expire(n *npc) {
	if n.trialSummon || n.data != nil && n.data.ID == 27101 {
		if !n.mu.TryLock() {
			return
		}
		defer n.mu.Unlock()
		if n.resolving && !n.killUncertain {
			return
		}
	}
	delete(w.live, n)
}

func (w *dutySpirits) snapshot(now time.Time) []*npc {
	w.mu.Lock()
	defer w.mu.Unlock()
	var list []*npc
	for n, end := range w.live {
		if !end.IsZero() && !now.Before(end) {
			w.expire(n)
			continue
		}
		list = append(list, n)
	}
	return list
}

// Claim the exact speaking NPC. On a rejected transaction the spirit can
// be used again until its original timeout.
func (w *dutySpirits) claim(n *npc, now time.Time) (time.Time, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	end := w.live[n]
	delete(w.live, n)
	return end, now.Before(end)
}
func (w *dutySpirits) restore(n *npc, end time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.live[n] = end
}

// Tatoma and the leader are shared singletons. Repeat conversations with
// the dark elf replenish the missing members of the local ambush only.
func (g *Game) spawnTrial(id int32, where point, now time.Time, repeat bool, draw func(int) int) {
	w := &g.spirits
	w.mu.Lock()
	defer w.mu.Unlock()
	if id == 27134 {
		where = point{-93254, 147559, -2679}
	}
	if id == 27123 {
		where = point{-97441, 106585, -3405}
	}
	add := func(kind, count int32, seconds time.Duration) {
		for n, end := range w.live {
			if !end.IsZero() && !now.Before(end) {
				w.expire(n)
				continue
			}
			if n.data.ID != kind {
				continue
			}
			if kind == 27134 || kind == 27123 {
				if n.health(now, 0) > 0 {
					return
				}
			} else if repeat && nearCell(cellID(n.location()), cellID(where)) {
				count--
			}
		}
		for ; count > 0; count-- {
			pos := where
			if kind != 27134 && kind != 27123 {
				pos.x += trialOffset(draw)
				pos.y += trialOffset(draw)
			}
			g.spawnDutyLocked(q.Outcome{Spawn: kind, Lifetime: seconds * time.Second}, pos, now)
		}
	}
	switch id {
	case 27124, 27125:
		add(id, 3, 300)
	case 27127:
		add(27126, 2, 300)
		add(id, 1, 300)
	default:
		add(id, 1, 200)
	}
}

// Quest.addSpawn uses two independent offsets, one per axis.
func trialOffset(draw func(int) int) int32 {
	v := int32(50 + draw(51))
	if draw(2) == 1 {
		return -v
	}
	return v
}

// CT0 409 has no timed despawn. Keep at most one living NPC per fixed
// location across sessions. A fresh conversation can replace a lost target.
func (g *Game) spawnOracle(stage int32) {
	w := &g.spirits
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.live == nil {
		w.live = map[*npc]time.Time{}
	}
	for idx, pos := range []point{{-92319, 154235, -3284}, {-92361, 154190, -3284}, {-92375, 154278, -3278}, {-93194, 147587, -2672}} {
		if (idx == 3) != (stage == 4) {
			continue
		}
		id := int32(27032 + idx)
		found := false
		for n := range w.live {
			if n.data.ID == id {
				found = true
				break
			}
		}
		if found {
			continue
		}
		d := g.oracleMobs[id]
		w.next++
		hp := int32(float64(float32(d.Stats.HP.Value)) * g.mods.conAt(d.Stats.Con))
		n := &npc{id: 0x28000000 + w.next, point: pos, data: d, hp: hp, maxHP: hp, heading: 2000}
		w.live[n] = time.Time{}
	}
}
func (g *Game) removeOracle(n *npc) {
	g.spirits.mu.Lock()
	delete(g.spirits.live, n)
	g.spirits.mu.Unlock()
}
