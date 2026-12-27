package interlude

import (
	"testing"
	"time"
)

// A 32-unit step is walkable. A wall or another floor must not be.
func TestPickupTerrain(t *testing.T) {
	for _, tc := range []struct {
		name string
		mask byte
		z    int16
		want bool
	}{
		{"step", 15, -3968, true}, {"wall", 14, -4000, false}, {"upper floor", 15, -3704, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := []byte{1}
			for i := range 64 {
				if i == 0 {
					b = cell(b, -4000, tc.mask)
				} else {
					b = cell(b, tc.z, 15)
				}
			}
			r, err := parseRegion(append(b, flatMap(-4000)[3:]...))
			if err != nil {
				t.Fatal(err)
			}
			c := &character{PosX: regionX + 8, PosY: regionY + 8, PosZ: -4000}
			s := play{selected: c, game: &Game{gamePack: gamePack{geo: r, classes: roster{0: {radius: [2]float64{9, 9}}}}}}
			to := point{c.PosX + 40, c.PosY, int32(tc.z)}
			if s.withinPickupRange(to) != tc.want {
				t.Fatal("unexpected pickup across terrain")
			}
			to.x += 6
			if s.withinPickupRange(to) {
				t.Fatal("outside radius")
			}
		})
	}
}

func TestFollowMovingTarget(t *testing.T) {
	r, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	p := gamePack{geo: r, classes: fixtureRoster()}
	n := &npc{id: 71, data: &npcData{Type: "Monster"}, point: point{spawnX + 800, spawnY, spawnZ}, maxHP: 30, hp: 30}
	s := testFighter(p, 0, n)
	defer s.leave()
	s.health = 100
	s.selected.PosX = spawnX
	s.target = n.id
	now := time.Now()
	if err = s.action(packet{4}.ints(n.id, 0, 0, 0).bytes(0), now); err != nil || s.closingOn != n {
		t.Fatal("approach", err)
	}
	moved := point{n.x, n.y + 300, n.z}
	n.moved.Store(&moved)
	if err = s.followTick(now.Add(499 * time.Millisecond)); err != nil || s.destination != n.point {
		t.Fatal("premature update", err)
	}
	if err = s.followTick(now.Add(500 * time.Millisecond)); err != nil || s.destination != moved || len(s.pending) != 0 {
		t.Fatal("stale route", err)
	}
	n.hp = 0
	if err = s.followTick(now.Add(time.Second)); err != nil || len(s.move.path) != 0 || s.closingOn != nil {
		t.Fatal("dead target", err)
	}
}
