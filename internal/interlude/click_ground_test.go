package interlude

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// West stairs in 20_18 at the Mitraell and Newbie Helper rows.
// Add a synthetic second floor to distinguish lag from a layer change.
func templeStairs() *region {
	tile := &region{data: []byte{0, 0, 0}}
	for bx := 25992 / 128; bx <= 28384/128; bx++ {
		tile.offsets[bx*256+11008/128] = len(tile.data)
		tile.data = append(tile.data, 2)
		for i := range 64 {
			x := bx*128 + i/8*16 + 8
			z := int16(-4232 + 8*(min(32, max(0, (27784-x)/16))+min(32, max(0, (27016-x)/16))))
			tile.data = cell(append(tile.data, 2), z+192, 15)
			tile.data = cell(tile.data, z, 15)
		}
	}
	return &region{tiles: map[[2]int32]*region{{20, 18}: tile}}
}

func checkTempleClick(t *testing.T, r *region, from, to point) {
	t.Helper()
	c := character{ObjectID: 123, PosX: from.x, PosY: from.y, PosZ: from.z}
	s := play{selected: &c, game: &Game{gamePack: gamePack{geo: r, classes: fixtureRoster()}}}
	now := time.Now()
	out := s.movement(packet{1}.ints(to.x, to.y, to.z, from.x, from.y, from.z, 1), now)
	if len(out) != 1 {
		t.Fatal(out)
	}
	msg := out[0]
	for i := 0; i < 20; i++ {
		a := position(&c)
		if len(msg) != 29 || msg[0] != 1 || readPoint(msg[17:]) != a {
			t.Fatal("missing leg", i, a, msg)
		}
		b := readPoint(msg[5:])
		if a == b || absDelta(a.z, b.z) > 48 {
			t.Fatal("unsafe leg", a, b)
		}
		now = now.Add(time.Minute)
		s.advance(now)
		if position(&c) != b {
			t.Fatal("wrong endpoint", position(&c), b)
		}
		if len(s.move.remaining) == 0 {
			if b != to || i == 0 {
				t.Fatal("early stop", i, b, to)
			}
			return
		}
		msg = s.beginSegment(now, len(s.move.clickTail) > 0)
	}
	t.Fatal("route did not terminate")
}

func TestTempleStairs(t *testing.T) {
	r := templeStairs()
	for _, y := range []int32{11008, 11056} {
		a, b := point{28384, y, -4232}, point{25992, y, -3720}
		checkTempleClick(t, r, a, b)
		checkTempleClick(t, r, b, a)
	}
}

func TestTempleTile(t *testing.T) {
	dir := os.Getenv("GEODATA_DIR")
	if dir == "" {
		t.Skip("requires 20_18.l2j")
	}
	tile, err := loadTile(filepath.Join(dir, "20_18.l2j"))
	if err != nil {
		t.Fatal(err)
	}
	r := &region{tiles: map[[2]int32]*region{{20, 18}: tile}}
	for _, pair := range [][2]point{
		{{28384, 11008, -4232}, {25992, 11008, -3720}},
		{{28384, 11056, -4232}, {25992, 11056, -3720}},
		{{28088, 11000, -4232}, {28088, 12952, -3720}},
	} {
		checkTempleClick(t, r, pair[0], pair[1])
		checkTempleClick(t, r, pair[1], pair[0])
	}
}

func TestTempleValidation(t *testing.T) {
	r := templeStairs()
	c := character{ObjectID: 123, PosX: 28384, PosY: 11008, PosZ: -4232}
	s := play{selected: &c, game: &Game{gamePack: gamePack{geo: r, classes: fixtureRoster()}}}
	now := time.Now()
	a := position(&c)
	s.movement(packet{1}.ints(25992, a.y, -3720, a.x, a.y, a.z, 1), now)
	heading := c.Heading
	validate := func(dz int32) []packet { return s.movement(packet{0x48}.ints(a.x, a.y, a.z+dz, 1, 0), now) }
	if len(validate(80)) != 0 || len(s.move.path) == 0 || position(&c) != a || c.Heading != heading {
		t.Fatal("same-floor drift interrupted route")
	}
	if got := validate(192); len(got) != 1 || got[0][0] != 0x61 || len(s.move.path)+len(s.move.remaining) != 0 || position(&c) != a {
		t.Fatal("other floor accepted", got)
	}
	if r.clickLeg([]point{a, {a.x + 1, a.y, a.z + 192}}) != nil {
		t.Fatal("crossed floors inside cell")
	}
}

func TestTempleBotClickKeepsOriginalRoute(t *testing.T) {
	r := templeStairs()
	now := time.Now()
	a, b := point{28384, 11008, -4232}, point{25992, 11008, -3720}
	for _, local := range []bool{true, false} {
		c := character{ObjectID: 123, PosX: a.x, PosY: a.y, PosZ: a.z}
		s := play{selected: &c, game: &Game{gamePack: gamePack{geo: r, classes: fixtureRoster()}}, localMapBot: local, worldBot: !local}
		out := s.movement(packet{1}.ints(b.x, b.y, b.z, a.x, a.y, a.z, 1), now)
		if len(out) != 1 || len(out[0]) != 29 || out[0][0] != 1 || readPoint(out[0][5:]) != b || s.move.clickTail != nil || len(s.move.remaining) != 0 {
			t.Fatal("bot received a player stair leg", local, out)
		}
		s.advance(now.Add(time.Minute))
		if position(&c) != b || s.nextSegment(now.Add(time.Minute)) != nil {
			t.Fatal("unexpected continuation", local)
		}
	}
}
