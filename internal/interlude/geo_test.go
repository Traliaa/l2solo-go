package interlude

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func flatMap(z int16) []byte                   { return bytes.Repeat(le.AppendUint16([]byte{0}, uint16(z)), 65536) }
func cell(b []byte, z int16, bits byte) []byte { return le.AppendUint16(b, uint16(z)<<1|uint16(bits)) }
func TestMapReader(t *testing.T) {
	b := []byte{1}
	for i := range 64 {
		b = cell(b, -4000+int16(i)*8, byte(i%16))
	}
	b = append(b, 2)
	for range 64 {
		b = cell(append(b, 2), -3000, 6)
		b = cell(b, -4000, 15)
	}
	b = append(b, flatMap(-3729)[6:]...)
	r, err := parseRegion(b)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		p    point
		want surface
	}{
		{point{regionX + 16, regionY + 32, 0}, surface{-3920, 10}},
		{point{regionX + 127, regionY + 255, -3060}, surface{-3000, 6}},
		{point{regionX, regionY + 128, -3980}, surface{-4000, 15}},
		{point{spawnX, spawnY, 0}, surface{-3729, 15}},
	} {
		got, ok := r.nearest(c.p)
		if !ok || got != c.want {
			t.Fatal(c, got)
		}
	}
	for _, bad := range [][]byte{nil, {3}, {2, 0}, {2, 126}, {2, 125}, {1}, b[:len(b)-1], append(b, 0)} {
		if _, err := parseRegion(bad); err == nil {
			t.Fatal("invalid region accepted")
		}
	}
	dir := t.TempDir()
	if _, err := loadRegion(dir); err == nil {
		t.Fatal("missing")
	}
	if err := os.WriteFile(filepath.Join(dir, "17_25.l2j"), b, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadRegion(dir); err != nil {
		t.Fatal(err)
	}
}
func TestGeoCollision(t *testing.T) {
	from := point{regionX + 8, regionY + 8, -4000}
	for _, tc := range []struct {
		index int
		mask  byte
		z     int16
		pass  bool
	}{
		{0, 15, -4000, true}, {0, 14, -4000, false}, {8, 13, -4000, true}, {1, 7, -4000, true}, {8, 11, -4000, false}, {1, 14, -4000, false}, {9, 15, -4096, true}, {9, 15, -3960, true}, {9, 15, -3952, false},
	} {
		b := []byte{1}
		for i := range 64 {
			if i == tc.index {
				b = cell(b, tc.z, tc.mask)
			} else {
				b = cell(b, -4000, 15)
			}
		}
		r, err := parseRegion(append(b, flatMap(-4000)[3:]...))
		if err != nil {
			t.Fatal(err)
		}
		goal := point{from.x + 16, from.y + 16, -4000}
		pass := r.canMoveToTarget(from, goal, geoPolicy{avoidObstructed: true, pathfinding: true})
		end := r.getValidLocation(from, goal, geoPolicy{pathfinding: true})
		if pass != tc.pass {
			t.Fatal(tc)
		}
		if tc.pass && end.z != int32(tc.z) {
			t.Fatal("height")
		}
	}
}
func TestMoveByClock(t *testing.T) {
	r, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	c := character{ObjectID: 123, PosX: spawnX, PosY: spawnY, PosZ: spawnZ}
	s := play{selected: &c, game: &Game{gamePack: gamePack{geo: r, classes: fixtureRoster()}}}
	now := time.Now()
	move := packet{1}.ints(spawnX+230, spawnY, spawnZ, 100, 200, 300, 1)
	for i := range move[:len(move)-1] {
		if s.movement(move[:i+1], now)[0][0] != 0x25 {
			t.Fatal("partial", i)
		}
	}
	for _, dest := range []point{{math.MaxInt32, 0, 0}, {spawnX + 9901, spawnY, spawnZ}, {spawnX + 12, spawnY, math.MinInt32}, {regionX - 1, regionY, 0}} {
		if r.destinations(position(&c), dest) != nil {
			t.Fatal(dest)
		}
	}
	got := s.movement(move, now)
	if !bytes.Equal(got[0], packet{1}.ints(123, spawnX+230, spawnY, spawnZ, spawnX, spawnY, spawnZ)) {
		t.Fatal(got)
	}
	s.advance(now.Add(time.Second))
	if c.PosX != spawnX+115 {
		t.Fatal("speed", c)
	}
	if reply := s.movement(packet{0x48}.ints(c.PosX, c.PosY, c.PosZ, 0, 0), now.Add(time.Second)); len(reply) != 0 {
		t.Fatal(reply)
	}
	if reply := s.movement(packet{0x48}.ints(math.MinInt32, 0, 0, 0, 0), now.Add(time.Second)); reply[0][0] != 0x61 {
		t.Fatal(reply)
	}
	s.advance(now.Add(time.Minute))
	if c.PosX != spawnX+115 {
		t.Fatal("forged position")
	}
	s.movement(move, now)
	s.advance(now.Add(time.Second))
	if c.PosX != spawnX+230 {
		t.Fatal("arrival")
	}
	if s.movement(packet{1}.zero(28), now)[0][0] != 0x47 {
		t.Fatal("stop")
	}
	s.game.geo = nil
	if s.movement(packet{1}.ints(spawnX, spawnY, spawnZ, 0, 0, 0, 1), now)[0][0] != 0x25 {
		t.Fatal("missing map")
	}
}

func TestHeadingIsNotVehicle(t *testing.T) {
	c := character{ObjectID: 111, Heading: 32768}
	if le.Uint32(fixtureRoster().userInfo(c, nil)[13:]) != 0 || le.Uint32(location(c)[17:]) != 32768 {
		t.Fatal("heading in vehicle field")
	}
}

func TestChangeSpeedInMotion(t *testing.T) {
	r, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	c := character{ObjectID: 123, PosX: spawnX, PosY: spawnY, PosZ: spawnZ}
	s := play{selected: &c, game: &Game{gamePack: gamePack{geo: r, classes: fixtureRoster()}}}
	now := time.Now()
	s.movement(packet{1}.ints(spawnX+300, spawnY, spawnZ, spawnX, spawnY, spawnZ, 1), now)
	for i := 1; i <= 10; i++ {
		s.advance(now.Add(time.Duration(i) * 100 * time.Millisecond))
	}
	got := s.changeSpeed(packet{0x1c}.ints(0), now.Add(time.Second))
	if !bytes.Equal(got, packet{0x2e}.ints(123, 0, 0)) || c.PosX != spawnX+115 {
		t.Fatal(got, c)
	}
	for _, bad := range []packet{nil, {0x45}, packet{0x1c}.ints(2), packet{0x45}.ints(3, 0).bytes(0)} {
		if s.changeSpeed(bad, now.Add(time.Second))[0] != 0x25 || !s.walking {
			t.Fatal("invalid speed accepted")
		}
	}
	got = s.changeSpeed(packet{0x45}.ints(1, 0).bytes(0), now.Add(2*time.Second))
	if !bytes.Equal(got, packet{0x2e}.ints(123, 1, 0)) || c.PosX != spawnX+185 {
		t.Fatal(got, c)
	}
	s.advance(now.Add(3 * time.Second))
	if c.PosX != spawnX+300 || len(s.move.path) != 0 {
		t.Fatal("incorrect arrival", c)
	}
}

func TestTileBoundary(t *testing.T) {
	dir := t.TempDir()
	for i, name := range []string{"17_25.l2j", "18_25.l2j"} {
		if err := os.WriteFile(filepath.Join(dir, name), flatMap(int16(-4000+8*i)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	r, err := loadRegion(dir)
	if err != nil {
		t.Fatal(err)
	}
	a, b := point{-65544, spawnY, -4000}, point{-65528, spawnY, -3992}
	cfg := geoPolicy{true, true}
	if !r.canMoveToTarget(a, b, cfg) || !r.canMoveToTarget(b, a, cfg) {
		t.Fatal("boundary blocked")
	}
	if path := r.destinations(a, b); len(path) != 1 || path[0] != b {
		t.Fatal(path)
	}
	if _, ok := r.nearest(point{0, 0, 0}); ok {
		t.Fatal("unloaded tile")
	}
}
