//go:build localdev && botworldtest

package interlude

// The owner loop mutates the index only between decision phases. Moving
// inside a cell changes coordinates but not membership in any visible set.
func (x *localSight) changed(k point, n *npc, at point, membership bool) {
	for dx := int32(-1); dx <= 1; dx++ {
		for dy := int32(-1); dy <= 1; dy++ {
			for dz := int32(-1); dz <= 1; dz++ {
				key := point{k.x + dx, k.y + dy, k.z + dz}
				if v := x.views[key]; v != nil {
					if membership {
						delete(x.views, key)
					} else {
						v.observed[n.id] = at
					}
				}
			}
		}
	}
}

func (x *localSight) unlink(n *npc, k point) {
	bucket := x.mobile[k]
	i, last := x.slots[n], len(bucket)-1
	bucket[i] = bucket[last]
	x.slots[bucket[i]] = i
	bucket[last] = nil
	if last == 0 {
		delete(x.mobile, k)
	} else {
		x.mobile[k] = bucket[:last]
	}
	delete(x.slots, n)
	x.changed(k, n, point{}, true)
}

func (x *localSight) update(mobiles []*npc, static int) {
	clear(x.present)
	for i, n := range mobiles {
		x.present[n] = true
		if _, ok := x.positions[n]; !ok {
			x.contacts[n] = &localContact{n: n}
			if n.data.AI.Aggressive {
				x.aggressive++
			}
			if i >= static {
				x.temporary[n] = true
			}
		}
		x.relocate(n)
	}
	if len(x.present) == len(x.positions) {
		return
	}
	for n, at := range x.positions {
		if x.present[n] {
			continue
		}
		x.unlink(n, cellID(at))
		delete(x.positions, n)
		delete(x.contacts, n)
		delete(x.pursuing, n)
		delete(x.temporary, n)
		if n.data.AI.Aggressive {
			x.aggressive--
		}
	}
}

func (x *localSight) relocate(n *npc) bool {
	at := n.location()
	old, ok := x.positions[n]
	if ok && old == at {
		return false
	}
	k := cellID(at)
	x.positions[n] = at
	if ok {
		prev := cellID(old)
		if prev == k {
			x.changed(k, n, at, false)
			return false
		}
		x.unlink(n, prev)
	}
	x.slots[n] = len(x.mobile[k])
	x.mobile[k] = append(x.mobile[k], n)
	x.changed(k, n, at, true)
	return true
}

// Chase, return and respawn can move a monster after the initial visibility
// pass. Publish those moves before parties choose targets in the same tick.
func (x *localSight) refreshMoves(owned []*play) {
	crossed := false
	for _, c := range x.seen {
		if x.relocate(c.n) {
			crossed = true
		}
	}
	if crossed {
		for _, s := range owned {
			x.bind(s)
		}
	}
}

func aggroTile(at point) point { return point{x: at.x >> 8, y: at.y >> 8} }

// The server still enforces visibility, actual range, geodata, hate and
// attack timing. Only local monsters explicitly marked aggressive opt in.
// Called with n.mu held. Never give a proximity pull damage or reward credit.
func (x *localSight) aggro(n *npc, s *play, engaged bool) {
	radius := n.data.AI.AggroRange
	if radius <= 0 || s.game.geo == nil {
		return
	}
	at := n.location()
	if engaged {
		// Local pursuit limit, measured from the spawn, independent of
		// the normal 300-unit drift threshold for walking home.
		limit := max(300, 2*float64(radius))
		for a := range n.hate {
			p := a.here.Load()
			if p == nil || !nearCell(cellID(at), cellID(p.point)) || distance3(n.point, at) > limit {
				delete(n.hate, a)
				delete(n.damage, a)
				delete(n.dragonHits, a)
			}
		}
		return
	}
	if n.homePath != nil || n.data.Stats.Run.Speed <= 0 {
		return
	}
	var best *participant
	nearest := float64(radius)
	tile := aggroTile(at)
	// Only adjacent visibility cells can contribute observers.
	span := min(16, 1+(radius>>8))
	for i := tile.x - span; i <= tile.x+span; i++ {
		for j := tile.y - span; j <= tile.y+span; j++ {
			for _, candidate := range x.actors[point{x: i, y: j}] {
				if candidate.visible[n.id] != n {
					continue
				}
				dest := position(candidate.selected)
				d := distance3(at, dest)
				if d > nearest || d == nearest && best != nil && candidate.actor.id >= best.id {
					continue
				}
				if s.game.geo.canSeeTarget(at, dest) {
					best, nearest = candidate.actor, d
				}
			}
		}
	}
	if best != nil {
		if n.damage == nil {
			n.damage = make(map[*participant]int64)
		}
		n.hate = map[*participant]int64{best: 1}
	}
}
