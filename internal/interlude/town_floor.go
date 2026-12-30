package interlude

// CT0 Spawn leaves static NPCs at the authored Z. Correct only sunken
// town spawns where a full 3x3 neighbourhood agrees on one walkable floor.
// A shop roof may be the only layer at this XY, so nearest alone is unsafe.
func (n *npc) alignTownFloor(g *region, towns, water []spawnZone) {
	if len(water) == 0 || len(towns) == 0 || n.data.Type == "BroadcastingTower" {
		return
	}
	h, ok := g.nearest(n.point)
	// Allow one packed height increment of rounding. Never lower a spawn
	// or lift it by more than a normal walking step.
	gap := int64(h.z) - int64(n.z)
	if !ok || h.mask == 0 || gap <= 8 || gap > maxStep {
		return
	}
	at := point{n.x, n.y, h.z}
	for _, z := range water {
		if z.covers(n.point) || z.covers(at) {
			return
		}
	}
	for _, z := range towns {
		if !z.covers(n.point) || !z.covers(at) {
			continue
		}
		for dx := int32(-16); dx <= 16; dx += 16 {
			for dy := int32(-16); dy <= 16; dy += 16 {
				if dx == 0 && dy == 0 {
					continue
				}
				v, found := g.nearest(point{n.x + dx, n.y + dy, n.z})
				if !found || v.mask == 0 || v.z != h.z {
					return
				}
			}
		}
		n.z = h.z
		return
	}
}
