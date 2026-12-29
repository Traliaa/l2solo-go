package interlude

import "sync"

// Each session is the sole publisher for its participant. Readers can share
// the index while a participant updates its immutable view inside one cell.
type peerIndex struct {
	mu    sync.RWMutex
	cells map[point][]*participant
}

func (idx *peerIndex) publish(a *participant, v *peerView) {
	old := a.view.Load()
	if a.indexed && old != nil && v != nil && cellID(old.point) == cellID(v.point) {
		a.publishView(v)
		return
	}
	idx.mu.Lock()
	defer idx.mu.Unlock()
	defer func() { a.indexed = v != nil }()
	if a.indexed && old != nil {
		k := cellID(old.point)
		group := idx.cells[k]
		last := len(group) - 1
		group[a.cellSlot] = group[last]
		group[a.cellSlot].cellSlot = a.cellSlot
		group[last] = nil
		if last == 0 {
			delete(idx.cells, k)
		} else {
			idx.cells[k] = group[:last]
		}
	}
	a.publishView(v)
	if v != nil {
		if idx.cells == nil {
			idx.cells = make(map[point][]*participant)
		}
		k := cellID(v.point)
		a.cellSlot = len(idx.cells[k])
		idx.cells[k] = append(idx.cells[k], a)
	}
}

// Collect only the 3x3x3 neighborhood used by nearCell. Never write packets
// while holding the index lock. The old snapshot remains valid during diffing.
func (s *play) nearbyPeers() map[int32]knownPeer {
	idx := &s.game.visibility
	k := cellID(position(s.selected))
	next := s.sparePeers
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	for x := k.x - 1; x <= k.x+1; x++ {
		for y := k.y - 1; y <= k.y+1; y++ {
			for z := k.z - 1; z <= k.z+1; z++ {
				group := idx.cells[point{x, y, z}]
				for _, a := range group {
					if a.id == s.selected.ObjectID {
						continue
					}
					if next == nil {
						next = make(map[int32]knownPeer, len(group))
					}
					next[a.id] = knownPeer{a, a.view.Load()}
				}
			}
		}
	}
	return next
}
