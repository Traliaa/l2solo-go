// Package combatview groups transient battle animations for a single arena.
// Never filter authoritative state, targeting or damage through this package.
package combatview

// Sector identifies a group of spectators within one world instance.
type Sector struct{ x, y, z int32 }

func floor(v, width int32) int32 {
	q := v / width
	if v%width < 0 {
		q--
	}
	return q
}

// At maps world coordinates to sectors, including negative map positions.
func At(x, y, z int32) Sector { return Sector{floor(x, 96), floor(y, 96), floor(z, 96)} }

// Compact uses a shorter 64-unit sector edge for dense arenas.
// Use one mapping for all observers and endpoints throughout a batch.
func Compact(x, y, z int32) Sector { return Sector{floor(x, 64), floor(y, 64), floor(z, 64)} }

// Batch belongs to one simulation loop. Register all observers from the same
// snapshot as the attacks, add events in order, then drain before resetting.
// All observers in a sector share plaintext. Encrypt per session on a copy.
type Batch struct {
	sectors map[Sector][]byte
}

// Watch registers a recipient sector. Repeated registrations are harmless.
func (b *Batch) Watch(s Sector) {
	if b.sectors == nil {
		b.sectors = make(map[Sector][]byte)
	}
	if _, ok := b.sectors[s]; !ok {
		b.sectors[s] = nil
	}
}

func (s Sector) near(t Sector) bool {
	dx, dy, dz := s.x-t.x, s.y-t.y, s.z-t.z
	return dx >= -1 && dx <= 1 && dy >= -1 && dy <= 1 && dz >= -1 && dz <= 1
}

// Add routes an animation to the union of both neighborhoods, once each.
func (b *Batch) Add(from, to Sector, data []byte) {
	Visit(from, to, func(s Sector) {
		if frame, ok := b.sectors[s]; ok {
			b.sectors[s] = append(frame, data...)
		}
	})
}

func around(center, first Sector, visit func(Sector)) {
	for x := center.x - 1; x <= center.x+1; x++ {
		for y := center.y - 1; y <= center.y+1; y++ {
			for z := center.z - 1; z <= center.z+1; z++ {
				s := Sector{x, y, z}
				if center != first && s.near(first) {
					continue
				}
				visit(s)
			}
		}
	}
}

// Bytes returns a read-only view valid until the next mutation.
func (b *Batch) Bytes(s Sector) []byte {
	v := b.sectors[s]
	return v[:len(v):len(v)]
}

// Reset discards recipients and packets, including sectors vacated by movement.
func (b *Batch) Reset() { clear(b.sectors) }

// Next starts a new frame for an unchanged audience. Use Reset instead when
// participants change sectors. The loop retains one buffer per occupied sector.
func (b *Batch) Next() {
	for s, v := range b.sectors {
		b.sectors[s] = v[:0]
	}
}

// Visit visits the union once, including both endpoints. The callback must
// not change the sector mapping during the traversal.
func Visit(from, to Sector, visit func(Sector)) {
	around(from, from, visit)
	if to != from {
		around(to, from, visit)
	}
}
