package interlude

import (
	"sync"
	"time"

	q "l2solo/internal/interlude/quest212"
)

// Temporary NPCs are shared by all sessions. The static spawn index is
// immutable after pack loading. Never hold this lock across a database call.
type dutySpirits struct {
	mu   sync.Mutex
	next int32
	live map[*npc]time.Time
}

func (g *Game) spawnDuty(o q.Outcome, where point, now time.Time) {
	d := g.duty.spirits[o.Spawn]
	n := &npc{data: d, point: where}
	if n.monster() {
		n.maxHP = int32(float64(float32(d.Stats.HP.Value)) * g.mods.conAt(d.Stats.Con))
		n.hp = n.maxHP
	}
	w := &g.spirits
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.live == nil {
		w.live = map[*npc]time.Time{}
	}
	w.next++
	n.id = 0x28000000 + w.next
	w.live[n] = now.Add(o.Lifetime)
}

func (w *dutySpirits) snapshot(now time.Time) []*npc {
	w.mu.Lock()
	defer w.mu.Unlock()
	var list []*npc
	for n, end := range w.live {
		if !now.Before(end) {
			delete(w.live, n)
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
