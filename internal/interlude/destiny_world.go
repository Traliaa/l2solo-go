package interlude

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

func (p *gamePack) indexSoulObjects() error {
	for _, id := range []int32{31748, 31752} {
		var objects []*npc
		for _, group := range p.npcs {
			for _, n := range group {
				if n.data.ID == id {
					objects = append(objects, n)
				}
			}
		}
		if len(objects) != 4 {
			return fmt.Errorf("expected 4 instances of %d, got %d", id, len(objects))
		}
		slices.SortFunc(objects, func(a, b *npc) int { return int(a.id - b.id) })
		for i, n := range objects {
			n.soulBit = 1 << i
		}
	}
	return nil
}
func (s *play) liveDestiny(n *npc) bool {
	w := &s.game.spirits
	w.mu.Lock()
	defer w.mu.Unlock()
	return time.Now().Before(w.live[n]) && (n.dwarfOwner == 0 || n.dwarfOwner == s.actor.id)
}
func (s *play) spawnUnicorn(now time.Time) {
	s.unicornAt = time.Time{}
	if s.journal[242] != 10 || s.activeSlot == 0 {
		return
	}
	w := &s.game.spirits
	w.mu.Lock()
	defer w.mu.Unlock()
	for n, end := range w.live {
		if n.data.ID == 31747 && n.dwarfOwner == s.actor.id && now.Before(end) {
			return
		}
	}
	n := s.game.spawnTemporaryLocked(s.game.dwarves.summons[31747], point{85884, -76588, -3470}, now.Add(2*time.Minute))
	n.dwarfOwner = s.actor.id
}
func (s *play) stabBaium(n *npc) error {
	for _, item := range s.bag() {
		if item.EquippedSlot != 7 || item.ItemID != 4665 {
			continue
		}
		n.mu.Lock()
		alive := n.hp > 0 && !n.resolving
		n.mu.Unlock()
		if !alive {
			return nil
		}
		err := s.runDwarf(&dwarfStep{q: 234, n: 29020, action: "stab"})
		if errors.Is(err, errRefused) {
			return nil
		}
		return err
	}
	return nil
}
func (s *play) destinyKill(n *npc) error {
	id := n.data.ID
	if chest := map[int32]int32{25035: 31027, 25054: 31028, 25126: 31029, 25220: 31030}[id]; chest != 0 {
		at := n.location()
		w := &s.game.spirits
		w.mu.Lock()
		defer w.mu.Unlock()
		s.game.spawnTemporaryLocked(s.game.dwarves.summons[chest], at, time.Now().Add(120*time.Second))
		return nil
	}
	var q int32
	switch {
	case id == 20657 || id == 20658 || id >= 27182 && id <= 27184 || id == 20829 || id == 20828:
		q = 348
	case id == 20965 || id == 21090:
		q = 235
	case id == 27113 || id == 20244 || id == 20245 || id >= 21508 && id <= 21512:
		q = 241
	case id == 27317:
		q = 242
	case id == 21541 || id == 21544 || id == 25325:
		q = 246
	case reagentDrops[id][0] != 0:
		q = 373
	default:
		return nil
	}
	if id == 20828 && s.journal[373] > 0 {
		if err := s.runDwarf(&dwarfStep{q: 373, n: id, action: "kill"}); err != nil && !errors.Is(err, errRefused) {
			return err
		}
	}
	if s.journal[q] <= 0 {
		return nil
	}
	e := s.runDwarf(&dwarfStep{q: q, n: id, action: "kill"})
	if errors.Is(e, errRefused) {
		return nil
	}
	return e
}
